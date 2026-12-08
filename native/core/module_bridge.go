package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	modulecore "duanjuapp/native/modulecore"
)

var moduleCoreBridge struct {
	once sync.Once
	err  error
}

var moduleSourceAliases = map[string]string{
	sourceHuangju:         "huangju",
	sourceDSD:             "dsd",
	sourceHuangguoVideo:   "huangguo-video",
	sourceHuangguoAI:      "huangguoai",
	sourceCloudFront:      "huangguo-old",
	sourceHuangdou:        "huangdou",
	"beabox":              "beabox",
	"chaoliu":             "chaoliu",
	"duanju-one":          "duanju-one",
	"hanime1":             "hanime1",
	"ikanbot":             "ikanbot",
	"jinguoduanju":        "jinguoduanju",
	"missav":              "missav",
	"sorani":              "sorani",
}

func moduleRegistrySource(source string) (string, bool) {
	moduleID, found := moduleSourceAliases[canonicalProviderSource(source)]
	return moduleID, found
}

func (engine *nativeEngine) moduleCoreRequest(payload map[string]any) (map[string]any, error) {
	moduleCoreBridge.once.Do(func() {
		base := filepath.Join(engine.directory, "module-core")
		cache := filepath.Join(base, "cache")
		downloads := filepath.Join(base, "downloads")
		for _, directory := range []string{base, cache, downloads} {
			if err := os.MkdirAll(directory, 0o700); err != nil {
				moduleCoreBridge.err = err
				return
			}
		}
		_, err := moduleCoreCall(map[string]any{
			"action":    "initialize",
			"directory": base,
			"cache":     cache,
			"downloads": downloads,
		})
		moduleCoreBridge.err = err
	})
	if moduleCoreBridge.err != nil {
		return nil, moduleCoreBridge.err
	}
	return moduleCoreCall(payload)
}

func moduleCoreCall(payload map[string]any) (map[string]any, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	raw := modulecore.NativeRequest(string(body))
	var envelope struct {
		OK    bool            `json:"ok"`
		Error string          `json:"error"`
		Data  json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		return nil, errors.New("站源模块返回格式无效")
	}
	if !envelope.OK {
		if envelope.Error == "" {
			envelope.Error = "站源模块处理失败"
		}
		return nil, errors.New(envelope.Error)
	}
	var data map[string]any
	if len(envelope.Data) > 0 && string(envelope.Data) != "null" {
		if err := json.Unmarshal(envelope.Data, &data); err != nil {
			return nil, err
		}
	}
	return data, nil
}

func (engine *nativeEngine) moduleCatalog(input nativeInput) (nativeCatalogResult, error) {
	moduleID, found := moduleRegistrySource(input.Source)
	if !found {
		return nativeCatalogResult{}, errors.New("请选择有效站源")
	}
	action := "catalog"
	if input.Query != "" {
		action = "search"
	}
	payload := map[string]any{
		"action":   action,
		"source":   moduleID,
		"page":     max(1, input.Page),
		"category": input.Category,
		"query":    input.Query,
		"force":    input.Force,
	}
	data, err := engine.moduleCoreRequest(payload)
	if err != nil {
		return nativeCatalogResult{}, err
	}
	result := nativeCatalogResult{Items: []nativeDrama{}, Page: max(1, input.Page)}
	if raw, ok := data["items"]; ok {
		body, _ := json.Marshal(raw)
		var items []nativeDrama
		if json.Unmarshal(body, &items) == nil {
			for _, item := range items {
				if item.ID != "" {
					result.Items = append(result.Items, item)
				}
			}
		}
	}
	result.HasMore, _ = data["hasMore"].(bool)
	result.Warning, _ = data["warning"].(string)
	if page, ok := data["page"].(float64); ok && page >= 1 {
		result.Page = int(page)
	}
	result.LocalSearch, _ = data["localSearch"].(bool)
	result.Fresh, _ = data["fresh"].(bool)
	return result, nil
}

func (engine *nativeEngine) moduleCached(source, category string) (nativeCatalogResult, error) {
	moduleID, found := moduleRegistrySource(source)
	if !found {
		return nativeCatalogResult{}, errors.New("请选择有效站源")
	}
	data, err := engine.moduleCoreRequest(map[string]any{
		"action":   "cached",
		"source":   moduleID,
		"category": category,
	})
	if err != nil {
		return nativeCatalogResult{}, err
	}
	result := nativeCatalogResult{Items: []nativeDrama{}, Page: 1}
	if raw, ok := data["items"]; ok {
		body, _ := json.Marshal(raw)
		var items []nativeDrama
		if json.Unmarshal(body, &items) == nil {
			for _, item := range items {
				if item.ID != "" {
					result.Items = append(result.Items, item)
				}
			}
		}
	}
	result.HasMore, _ = data["hasMore"].(bool)
	if page, ok := data["page"].(float64); ok && page >= 1 {
		result.Page = int(page)
	}
	return result, nil
}

func (engine *nativeEngine) moduleCategories(source string, force bool) ([]nativeCategory, error) {
	moduleID, found := moduleRegistrySource(source)
	if !found {
		return nil, errors.New("请选择有效站源")
	}
	data, err := engine.moduleCoreRequest(map[string]any{
		"action": "categories",
		"source": moduleID,
		"force":  force,
	})
	if err != nil {
		return nil, err
	}
	raw, ok := data["items"]
	if !ok {
		return nil, errors.New("站源模块没有返回分类")
	}
	body, _ := json.Marshal(raw)
	var items []nativeCategory
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, errors.New("站源模块分类格式无效")
	}
	if len(items) > 32 {
		items = items[:32]
	}
	return items, nil
}

func moduleDramaSource(drama nativeDrama) (string, bool) {
	if id, ok := moduleRegistrySource(sourceFromDramaID(drama.ID)); ok {
		return id, true
	}
	return moduleRegistrySource(drama.Source)
}

func (engine *nativeEngine) moduleDetail(drama nativeDrama) (map[string]any, error) {
	moduleID, found := moduleDramaSource(drama)
	if !found {
		return nil, errors.New("请选择有效站源")
	}
	payload := map[string]any{"action": "detail", "source": moduleID, "drama": drama}
	data, err := engine.moduleCoreRequest(payload)
	if err != nil {
		return nil, err
	}
	merged := map[string]any{}
	if raw, ok := data["drama"]; ok {
		merged["drama"] = raw
	}
	if raw, ok := data["chapters"]; ok {
		merged["chapters"] = raw
	}
	return merged, nil
}

func (engine *nativeEngine) modulePlayback(action string, input nativeInput) (nativePlan, error) {
	moduleID, found := moduleDramaSource(input.Drama)
	if !found {
		return nativePlan{}, errors.New("请选择有效站源")
	}
	payload := map[string]any{
		"action":   action,
		"source":   moduleID,
		"drama":    input.Drama,
		"chapter":  input.Chapter,
		"index":    input.Index,
		"quality":  input.Quality,
		"sequence": input.Sequence,
	}
	if input.Session != "" {
		payload["session"] = input.Session
	}
	if action == "fallback" {
		payload["session"] = input.Session
	}
	data, err := engine.moduleCoreRequest(payload)
	if err != nil {
		return nativePlan{}, err
	}
	body, _ := json.Marshal(data)
	var plan nativePlan
	if err := json.Unmarshal(body, &plan); err != nil {
		return nativePlan{}, errors.New("站源模块播放信息格式无效")
	}
	if plan.Session != "" {
		engine.trackModuleSession(plan.Session)
	}
	return plan, nil
}

func (engine *nativeEngine) trackModuleSession(session string) {
	if session == "" {
		return
	}
	engine.moduleMu.Lock()
	if engine.moduleSessions == nil {
		engine.moduleSessions = map[string]bool{}
	}
	engine.moduleSessions[session] = true
	engine.moduleMu.Unlock()
}

func (engine *nativeEngine) moduleSessionActive(session string) bool {
	if session == "" {
		return false
	}
	engine.moduleMu.Lock()
	active := engine.moduleSessions[session]
	engine.moduleMu.Unlock()
	return active
}

func (engine *nativeEngine) moduleFallback(session string) (nativePlan, error) {
	if !engine.moduleSessionActive(session) {
		return nativePlan{}, errors.New("播放会话已失效，请重新播放")
	}
	data, err := engine.moduleCoreRequest(map[string]any{
		"action":  "fallback",
		"session": session,
	})
	if err != nil {
		return nativePlan{}, err
	}
	body, _ := json.Marshal(data)
	var plan nativePlan
	if err := json.Unmarshal(body, &plan); err != nil {
		return nativePlan{}, errors.New("站源模块播放信息格式无效")
	}
	if plan.Session != "" {
		engine.trackModuleSession(plan.Session)
	}
	return plan, nil
}

func (engine *nativeEngine) moduleCover(drama nativeDrama, force bool, prepare bool) (map[string]any, error) {
	moduleID, found := moduleDramaSource(drama)
	if !found {
		return nil, errors.New("请选择有效站源")
	}
	action := "cover"
	if prepare {
		action = "prepareCover"
	}
	return engine.moduleCoreRequest(map[string]any{
		"action": action,
		"source": moduleID,
		"drama":  drama,
		"force":  force,
	})
}

func (engine *nativeEngine) moduleReleasePlayback(session string) {
	if session == "" || !engine.moduleSessionActive(session) {
		return
	}
	engine.moduleMu.Lock()
	delete(engine.moduleSessions, session)
	engine.moduleMu.Unlock()
	_, _ = engine.moduleCoreRequest(map[string]any{"action": "release", "session": session})
}

func (engine *nativeEngine) moduleCancelPlayback(sequence int64) {
	if sequence <= 0 {
		return
	}
	_, _ = engine.moduleCoreRequest(map[string]any{"action": "cancelPlayback", "sequence": sequence})
}
