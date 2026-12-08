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

    private var closePlacement: ToolbarItemPlacement {
        #if os(iOS)
        .topBarLeading
        #else
        .navigation
        #endif
    }

    var body: some View {
        NavigationStack {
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
                    } else if results.isEmpty && !query.isEmpty {
                        EmptyStateView(
                            icon: "magnifyingglass",
                            title: "没有找到相关剧集",
                            message: localOnlyHint
                        )
                    } else if results.isEmpty {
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
                    } else {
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
                    }
                }
                .padding(Metrics.pagePadding)
            }
            .background(AppBackground())
            .navigationTitle(app.currentChannel == .hongguo ? "搜索" : "搜索 · \(app.currentChannel.shortTitle)")
            .inlineTitleChrome()
            .modifier(SearchFieldPlacement(text: $query, prompt: "在\(app.currentChannel.shortTitle)中搜索剧名"))
            .onSubmit { submit() }
            .onChange(of: query) { _, value in
                task?.cancel()
                guard !value.isEmpty else {
                    suggestions = []
                    results = []
                    return
                }
                guard app.currentChannel == .hongguo else {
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
        app.library.rememberSearch(keyword)
        loading = true
        error = nil
        Task {
            do {
                let page = try await app.api.catalog(source: app.currentChannel.sourceID, query: keyword)
                results = page.items
                suggestions = []
                localOnlyHint = page.localSearch
                    ? "当前频道只搜索已经加载过的剧集；回到发现页多翻几页再试。"
                    : nil
            } catch {
                self.error = error.localizedDescription
            }
            loading = false
        }
    }
}

private struct SearchFieldPlacement: ViewModifier {
    @Binding var text: String
    let prompt: String

    func body(content: Content) -> some View {
        #if os(iOS)
        content.searchable(text: $text, placement: .navigationBarDrawer(displayMode: .always), prompt: prompt)
        #else
        content.searchable(text: $text, prompt: prompt)
        #endif
    }
}
