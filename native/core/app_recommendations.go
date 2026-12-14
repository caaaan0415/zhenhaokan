package core

import (
	"context"
	"errors"
	"time"
)

type nativeRecommendationState struct {
	Query   hongguoRecommendationQuery `json:"query"`
	Page    int                        `json:"page"`
	HasMore bool                       `json:"hasMore"`
}

func nativeRecommendationKey(genre string) string { return sourceHongguo + "|recommendation:" + genre }

func (engine *nativeEngine) cachedRecommendations(genre string) (nativeCatalogResult, error) {
	if err := (hongguoRecommendationQuery{Genre: genre}).validate(); err != nil {
		return nativeCatalogResult{}, err
	}
	result := engine.nativeCached(nativeRecommendationKey(genre))
	engine.mu.Lock()
	_, found := engine.recommendations[genre]
	engine.mu.Unlock()
	if !found && len(result.Items) > 0 {
		result.Fresh, result.HasMore = false, false
		result.Warning = joinNativeWarnings(result.Warning, "推荐位置已失效，请刷新推荐")
	}
	return result, nil
}

func (engine *nativeEngine) nativeRecommendations(ctx context.Context, input nativeInput) (nativeCatalogResult, error) {
	genre := input.Category
	if err := (hongguoRecommendationQuery{Genre: genre}).validate(); err != nil {
		return nativeCatalogResult{}, err
	}
	unlock, err := engine.lockSourceCatalog(ctx, sourceHongguo)
	if err != nil {
		return nativeCatalogResult{}, err
	}
	defer unlock()
	if retried, err := engine.retryCatalogSave(); retried {
		cached, _ := engine.cachedRecommendations(genre)
		if err != nil || len(cached.Items) > 0 {
			return cached, nil
		}
	}
	cached, _ := engine.cachedRecommendations(genre)
	engine.mu.Lock()
	state, found := engine.recommendations[genre]
	engine.mu.Unlock()
	if !input.Force && found && len(cached.Items) > 0 && (input.Command != "more" || !state.HasMore) {
		return cached, nil
	}
	if !input.Force && !found && len(cached.Items) > 0 {
		return cached, nil
	}
	state = continueRecommendation(state, found, input.Force, genre)
	query := state.Query
	var page hongguoRecommendationPage
	for hop := 0; hop < 4; hop++ {
		page, err = engine.downloader.fetchHongguoRecommendations(ctx, query)
		if err != nil || len(page.Dramas) > 0 || !page.HasMore {
			break
		}
		if page.NextOffset <= query.Offset {
			err = errors.New("红果推荐分页未前进，可重试或重新获取")
			break
		}
		query.Offset = page.NextOffset
		if page.SessionID != "" {
			query.SessionID = page.SessionID
		}
	}
	if err != nil {
		if len(cached.Items) == 0 || errors.Is(err, context.Canceled) {
			return nativeCatalogResult{}, err
		}
		cached.Fresh = false
		cached.Warning = joinNativeWarnings(cached.Warning, publicError(err).Error())
		return cached, nil
	}
	if err := ctx.Err(); err != nil {
		return nativeCatalogResult{}, err
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if engine.recommendations == nil {
		engine.recommendations = map[string]nativeRecommendationState{}
	}
	key := nativeRecommendationKey(genre)
	previous := engine.catalogs[key]
	if input.Force {
		previous = nil
	}
	seen := make(map[string]bool, len(previous)+len(state.Query.Seen))
	for _, drama := range previous {
		seen[drama.ID] = true
	}
	for _, id := range state.Query.Seen {
		seen[id] = true
	}
	fresh := make([]nativeDrama, 0, len(page.Dramas))
	known := make(map[string]nativeDrama, len(engine.catalogs[sourceHongguo]))
	for _, drama := range engine.catalogs[sourceHongguo] {
		known[drama.ID] = drama
	}
	for _, drama := range page.Dramas {
		item := nativeNormalize(drama)
		if old, exists := known[item.ID]; exists {
			item = mergeNativeDrama(old, item)
		}
		if !seen[item.ID] {
			seen[item.ID] = true
			fresh = append(fresh, item)
		}
	}
	session := page.SessionID
	if session == "" {
		session = query.SessionID
	}
	if session == "" {
		session = state.Query.SessionID
	}
	if len(fresh) == 0 {
		offset := page.NextOffset
		if offset < query.Offset {
			offset = query.Offset
		}
		state.Query = hongguoRecommendationQuery{Genre: genre, Offset: offset, SessionID: session, Seen: state.Query.Seen}
		state.HasMore = page.HasMore
		engine.recommendations[genre] = state
		if err := engine.writeCatalogDiskLocked(); err != nil {
			return nativeCatalogResult{}, err
		}
		return nativeCatalogResult{}, errors.New("暂时没有新的推荐，请稍后再试")
	}
	items := mergeNativeCatalog(previous, fresh)
	identifiers := recommendationSeenIDs(state.Query.Seen, fresh)
	state.Query = hongguoRecommendationQuery{Genre: genre, Offset: page.NextOffset, SessionID: session, Seen: identifiers}
	state.Page++
	state.HasMore = page.HasMore
	engine.recommendations[genre] = state
	engine.catalogs[key] = items
	engine.catalogs[sourceHongguo] = mergeNativeCatalog(engine.catalogs[sourceHongguo], fresh)
	engine.hongguoCatalog = engine.downloader.hongguoCatalogSnapshot()
	engine.catalogStates[key] = nativeCatalogState{UpdatedAt: time.Now(), Page: state.Page, HasMore: state.HasMore}
	result := nativeCatalogResult{Items: append([]nativeDrama{}, items...), Page: state.Page, HasMore: state.HasMore, Fresh: true}
	if err := engine.writeCatalogDiskLocked(); err != nil {
		result.Fresh, result.Warning, result.saveError = false, err.Error(), err
	}
	return result, nil
}

func continueRecommendation(state nativeRecommendationState, found, force bool, genre string) nativeRecommendationState {
	if !found {
		return nativeRecommendationState{Query: hongguoRecommendationQuery{Genre: genre}, HasMore: true}
	}
	if force && !state.HasMore {
		return nativeRecommendationState{
			Query:   hongguoRecommendationQuery{Genre: genre, Seen: append([]string{}, state.Query.Seen...)},
			HasMore: true,
		}
	}
	if state.Query.Genre == "" {
		state.Query.Genre = genre
	}
	return state
}

func recommendationSeenIDs(prior []string, fresh []nativeDrama) []string {
	identifiers := make([]string, 0, len(prior)+len(fresh))
	seen := make(map[string]bool, len(prior)+len(fresh))
	for _, id := range prior {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		identifiers = append(identifiers, id)
	}
	for _, drama := range fresh {
		if drama.ID == "" || seen[drama.ID] {
			continue
		}
		seen[drama.ID] = true
		identifiers = append(identifiers, drama.ID)
	}
	if len(identifiers) > 540 {
		identifiers = identifiers[len(identifiers)-540:]
	}
	return identifiers
}
