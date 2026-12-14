import SwiftUI

struct SearchView: View {
    @Environment(AppModel.self) private var app
    @Environment(\.dismiss) private var dismiss
    @State private var query = ""
    @State private var results: [Drama] = []
    @State private var suggestions: [String] = []
    @State private var loading = false
    @State private var error: String?
    @State private var task: Task<Void, Never>?
    @State private var localOnlyHint: String?
    @State private var searchedKeyword = ""
    @State private var cancelRetryBudget = 1
    @FocusState private var searchFieldFocused: Bool

    private var closePlacement: ToolbarItemPlacement {
        #if os(iOS)
        .topBarLeading
        #else
        .navigation
        #endif
    }

    var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                searchHeader
                ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    if !suggestions.isEmpty && results.isEmpty {
                        ForEach(suggestions, id: \.self) { word in
                            Button {
                                query = word
                                submit()
                            } label: {
                                HStack {
                                    Image(systemName: "magnifyingglass")
                                        .foregroundStyle(Palette.textTertiary)
                                    Text(word)
                                        .font(Typography.body)
                                        .foregroundStyle(Palette.textPrimary)
                                    Spacer()
                                }
                                .padding(.vertical, 8)
                            }
                            .buttonStyle(.plain)
                        }
                    } else if loading {
                        ProgressView().tint(Palette.amber).frame(maxWidth: .infinity).padding(.top, 40)
                    } else if let error {
                        ErrorStateView(message: error) { submit() }
                    } else if !results.isEmpty {
                        LazyVGrid(columns: [GridItem(.adaptive(minimum: 160), spacing: Metrics.gridGap)], spacing: Metrics.gridGap) {
                            ForEach(results) { drama in
                                PosterArtwork(drama: drama)
                                    .contentShape(Rectangle())
                                    .onTapGesture {
                                        dismiss()
                                        app.play(drama)
                                    }
                                    .contextMenu {
                                        SourceMenuContent(drama: drama)
                                    } preview: {
                                        PosterPreviewCard(drama: drama)
                                    }
                            }
                        }
                    } else if !query.isEmpty && query == searchedKeyword {
                        EmptyStateView(
                            icon: "magnifyingglass",
                            title: "没有找到相关剧集",
                            message: localOnlyHint
                        )
                    } else if query.isEmpty {
                        ForEach(app.library.file.recentSearches, id: \.self) { word in
                            Button {
                                query = word
                                submit()
                            } label: {
                                HStack {
                                    Image(systemName: "clock.arrow.circlepath")
                                        .foregroundStyle(Palette.textTertiary)
                                    Text(word)
                                        .font(Typography.body)
                                        .foregroundStyle(Palette.textPrimary)
                                    Spacer()
                                    Image(systemName: "arrow.up.left")
                                        .foregroundStyle(Palette.textTertiary)
                                }
                                .padding(.vertical, 8)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
                    .padding(Metrics.pagePadding)
                }
            }
            .background(AppBackground())
            .navigationTitle(app.currentChannel == .hongguo ? "搜索" : "搜索 · \(app.currentChannel.shortTitle)")
            .inlineTitleChrome()
            .onSubmit { submit() }
            .onChange(of: query) { _, value in
                task?.cancel()
                if value != searchedKeyword {
                    searchedKeyword = ""
                }
                guard !value.isEmpty else {
                    suggestions = []
                    results = []
                    return
                }
                guard app.currentChannel == .hongguo, results.isEmpty, !loading else {
                    suggestions = []
                    return
                }
                task = Task {
                    try? await Task.sleep(nanoseconds: 300_000_000)
                    guard !Task.isCancelled else { return }
                    suggestions = (try? await app.api.suggestions(value)) ?? []
                }
            }
            .toolbar {
                ToolbarItem(placement: closePlacement) {
                    Button("关闭") { dismiss() }
                }
            }
        }
        .tint(Palette.amber)
    }

    private func submit() {
        let keyword = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !keyword.isEmpty else { return }
        guard !(loading && keyword == searchedKeyword) else { return }
        app.library.rememberSearch(keyword)
        task?.cancel()
        searchedKeyword = keyword
        cancelRetryBudget = 1
        NSLog("ZHSEARCH submit kw=\(keyword) channel=\(app.currentChannel.rawValue)")
        loading = true
        error = nil
        Task {
            do {
                let page = try await app.api.catalog(source: app.currentChannel.sourceID, query: keyword)
                NSLog("ZHSEARCH done kw=\(keyword) items=\(page.items.count)")
                results = page.items
                suggestions = []
                localOnlyHint = page.localSearch
                    ? "当前频道只搜索已经加载过的剧集；回到发现页多翻几页再试。"
                    : nil
            } catch {
                let message = error.localizedDescription
                if message == "context canceled" || error is CancellationError {
                    // 被新请求取代或超时取消：无结果时自动重提一次，界面保持加载。
                    if results.isEmpty, cancelRetryBudget > 0 {
                        cancelRetryBudget -= 1
                        submit()
                        return
                    }
                } else {
                    self.error = message
                }
            }
            loading = false
        }
    }
}

private extension SearchView {
    var searchHeader: some View {
        HStack(spacing: 10) {
            Button {
                app.searchSheet = false
            } label: {
                Image(systemName: "xmark")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(Palette.textPrimary)
                    .frame(width: 30, height: 30)
                    .background(Circle().fill(.ultraThinMaterial))
                    .overlay(Circle().strokeBorder(Color.white.opacity(0.12), lineWidth: 0.6))
            }
            .buttonStyle(.plain)
            .keyboardShortcut(.cancelAction)
            .accessibilityLabel("关闭")
            TextField("在\(app.currentChannel.shortTitle)中搜索剧名", text: $query)
                .textFieldStyle(.plain)
                .font(.system(size: 16))
                .onSubmit {
                    NSLog("ZHSEARCH onSubmit kw=\(query)")
                    submit()
                }
                .focused($searchFieldFocused)
                .task {
                    try? await Task.sleep(nanoseconds: 150_000_000)
                    guard !Task.isCancelled else { return }
                    searchFieldFocused = true
                }
            Button {
                submit()
            } label: {
                Text("搜索")
                    .font(.system(.footnote, weight: .semibold))
                    .foregroundStyle(Palette.textPrimary)
                    .padding(.horizontal, 14)
                    .frame(height: 30)
                    .background(Capsule().fill(.ultraThinMaterial))
                    .overlay(Capsule().strokeBorder(Color.white.opacity(0.12), lineWidth: 0.6))
            }
            .buttonStyle(.plain)
            .disabled(query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
        }
        .padding(.horizontal, Metrics.pagePadding)
        .padding(.vertical, 10)
        .background(AppBackground())
        .background {
            Button("提交搜索", action: submit)
                .keyboardShortcut(.defaultAction)
                .labelStyle(.titleOnly)
                .frame(width: 0, height: 0)
                .opacity(0)
        }
    }
}
