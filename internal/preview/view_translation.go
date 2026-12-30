package preview

import (
	"slices"
	"strings"
	"time"

	"glint/internal/domain"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const providerNameWeight = 520

const (
	textActionSize = 22
	textActionGap  = 4
)

var (
	translationSpring = ui.Animation{
		Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.1},
	}
	servicePreviewTransition = s.Of(ui.Animate(&ui.Transition{Animation: translationSpring, Height: true, Position: true, Pose: true, Opacity: true}), s.Enter(s.Y(7), s.Scale(0.985), s.Opacity(0)), s.Exit(s.Y(4), s.Scale(0.99), s.Opacity(0)))
)

type translationContent uint8

const (
	translationEmpty translationContent = iota
	translationProviders
	translationOutput
)

func (m *Model) TranslationView() {
	m.draftView = ui.NewSignal(m.Draft)
	m.themedView(func(d design) {
		c := ui.Current()
		now := ui.NewSignal(c.Now())
		frames := ui.OnFrame(func(frame ui.Frame) bool {
			now.Set(frame.Now)
			return m.translationAnimating(frame.Now)
		})
		ui.Watch(m.resultsView.Get, func(uint64, uint64) {
			now.Set(c.Now())
			frames.Start()
		})
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(translationTopPadding, 12, translationBottomPadding, 12)).Children(func() {
			m.translationHeader(d)
			m.translationComposer(d, now)
			m.languageBar(d)
			ui.DynamicOn(m.translationContent, func(content translationContent) {
				switch content {
				case translationOutput:
					m.translationResults(d, now)
				case translationProviders:
					m.translationServicePreviews(d)
				default:
					m.emptyTranslation(d)
				}
			})
		})
		panelWindowOutline(d)
	})
}

func (m *Model) translationContent() translationContent {
	m.resultsView.Get()
	m.configView.Get()
	if m.ShowDemo || (m.Task != nil && (len(m.Task.Results) > 0 || m.Task.Error != nil)) {
		return translationOutput
	}
	if len(m.enabledTranslationServices()) > 0 {
		return translationProviders
	}
	return translationEmpty
}

func (m *Model) translationAnimating(now time.Time) bool {
	if !m.translationVisible {
		return false
	}
	if m.IsScreenshotRecognizing() {
		return true
	}
	if m.StreamingActive(now) {
		return true
	}
	if m.Task != nil {
		for _, result := range m.Task.Results {
			if serviceActivityVisible(result.State) {
				return true
			}
		}
	}
	return false
}

func (m *Model) translationHeader(d design) {
	ui.Row().Style(s.Width(s.Fill), s.Height(translationHeaderHeight), s.NoShrink(true), s.Align(s.Center)).DragWindow().Children(func() {
		pinButton(d, m.messages(), m.Pinned, func() {
			m.Pinned = !m.Pinned
			if m.OnPinChange != nil {
				m.OnPinChange(m.Pinned)
			}
		})
		ui.Spacer()
		if m.OnOpenSettings != nil {
			settingsIconButton(d, m.messages().OpenSettings, func() {
				m.openSettings(SectionGeneral)
			})
		}
	})
}

func (m *Model) IsScreenshotRecognizing() bool {
	return m.Task != nil &&
		m.Task.Action == domain.ScreenshotTranslate &&
		m.Task.State == "running" &&
		m.Task.Phase == "ocr"
}

func (m *Model) translationComposer(d design, now *ui.Signal[time.Time]) {
	focus := ui.NewSignal(false)
	hovered := ui.NewSignal(false)
	composer := ui.Column().Key("translation-input-shell").Label("translation-input-shell").
		Style(s.Width(s.Fill), s.NoShrink(true), s.MarginY(composerMarginY), s.Padding(10, 12, 8, 12),
			s.Background(d.surface), s.Radius(12), s.BorderWidth(1), s.BorderColor(d.border),
			s.Hover(s.BorderColor(d.borderStrong)), s.When(focus, s.BorderColor(d.borderStrong)), buttonMotion).
		OnHover(hovered.Set)
	size := composer.Size()
	recognizing := func() bool {
		m.resultsView.Get()
		return m.IsScreenshotRecognizing()
	}
	applyCardElevation(composer, d).Children(func() {
		// Reserve one line for the actions so revealing them never moves the text.
		ui.DynamicOn(recognizing, func(active bool) {
			if active {
				t := m.messages()
				ui.Column().Key("translation-ocr-recognizing").
					Style(s.Width(s.Fill), s.Height(composerMinLines*composerLineHeight)).Children(func() {
					recognizingShimmerText(d, t.OCRRecognizing, composerLineHeight, now)
				})
				return
			}
			input := ui.TextAreaBase(m.draftView).Lines(composerMinLines, composerMaxLines)
			input.Element.Key("draft").AutoFocus().Label(m.messages().OriginalTextLabel).
				Style(s.Width(s.Fill), s.FontSize(13), s.FixedLineHeight(composerLineHeight), s.CaretColor(d.caret), s.SelectionColor(d.textSelection), s.TextColor(d.text)).
				OnFocus(func(on bool) { focus.Set(on) })
			showScroll := showScrollIndicator(input.Element, d, &m.composerScrollActivity)
			lines := input.TrackLines()
			ui.Watch(func() float32 { return lines.Get().ScrollY }, func(offset, previous float32) {
				if offset != previous {
					showScroll()
				}
			})
			input.OnChange(func() { m.Draft = m.draftView.Peek() })
			input.OnTextKey(func(key ui.TextKey) bool {
				if key.Key != ui.KeyEnter || key.Mods != 0 {
					return false
				}
				m.submitDraft(key.Text())
				return true
			})
			input.OnPaste(func(text string) bool {
				if strings.TrimSpace(text) == "" {
					return false
				}
				start, end := input.TextSelection()
				input.ReplaceText(start, end, text)
				m.Draft = m.draftView.Peek()
				m.submitDraft(m.Draft)
				return true
			})
			type composerLayout struct {
				height float32
				lines  ui.TextLines
			}
			ui.Watch(func() composerLayout {
				return composerLayout{height: size.Get().Height, lines: lines.Get()}
			}, func(current, _ composerLayout) {
				m.observeComposerHeight(current.height)
			})
		})
		m.composerTextActions(d, hovered)
	})
}

func (m *Model) composerTextActions(d design, hovered *ui.Signal[bool]) {
	const speakKey = "speak-draft"
	messages := m.messages()
	draft := m.draftView.Peek
	visible := func() bool {
		return hovered.Get() && strings.TrimSpace(m.draftView.Get()) != ""
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(textActionSize), s.MarginLeft(-4), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Width(3*textActionSize+2*textActionGap+8), s.Height(s.Fill),
			s.Gap(textActionGap), s.Align(s.Center)).Children(func() {
			ui.Show(visible, func() {
				if m.OnSpeak != nil {
					m.speakButton(d, speakKey, messages.SpeakOriginalText, messages.PlayingOriginalText,
						draft, func() string { return m.TranslationLanguages().Source }, textActionSize)
				}
				m.copyButton(d, "copy-draft", messages.CopyOriginalText, draft, textActionSize)
				m.favoriteButton(d, textActionSize)
			})
		})
		ui.Show(func() bool {
			speech := m.speechView.Get()
			return visible() && speech.key == speakKey && speech.failed
		}, func() {
			ui.Text(messages.OriginalSpeechFailed).Role(ui.RoleStatus).
				Style(s.FontSize(11), s.TextColor(d.errorText), s.SingleLine(true))
		})
	})
}

func (m *Model) favoriteButton(d design, size float32) ui.Element {
	c := ui.Current()
	t := m.messages()
	favorited := func() bool {
		m.favoritesView.Get()
		m.resultsView.Get()
		m.configView.Get()
		return m.matchingFavoriteID(m.draftView.Get()) != ""
	}
	button := ui.ButtonBase().Key("favorite-draft").Label(func() string {
		if favorited() {
			return t.RemoveFavorite
		}
		return t.AddFavorite
	}).Checked(favorited).Style(s.Width(size), s.Height(size), s.Radius(6),
		s.Cursor(s.CursorPointer), s.TextColor(d.actionIcon),
		s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)),
		s.Pressed(s.Background(d.surfaceActive), s.TextColor(d.text), s.Scale(0.92)),
		buttonPressMotion)
	button.OnClick(func() {
		m.toggleCurrentFavorite(m.draftView.Peek(), c.Now())
	})
	button.Children(func() {
		ui.Icon(func() *ui.SVG {
			if favorited() {
				return iconStarFilled
			}
			return iconStar
		}).Style(s.Width(14.5), s.Height(14.5), s.TextColor(d.actionIcon),
			s.When(favorited, s.TextColor(d.primary))).ContentTransition(iconSwapTransition)
	})
	return button
}

func (m *Model) submitDraft(text string) {
	if text == "" {
		return
	}
	if m.OnSubmit != nil {
		m.OnSubmit(text)
		return
	}
	m.ShowDemo = true
	m.resultsView.Update(nextRevision)
}

type translationResultKey struct {
	query string
	id    string
}

func (m *Model) translationResults(d design, now *ui.Signal[time.Time]) {
	m.translationResultsScroll(d, func() {
		keys := func() []translationResultKey {
			m.resultsView.Get()
			if m.Task == nil {
				return []translationResultKey{{id: "demo-zhipu"}, {id: "demo-deepl"}}
			}
			query := m.Task.Ref.QueryID
			if len(m.Task.Results) == 0 && m.Task.Error != nil {
				return []translationResultKey{{query: query, id: "task-error"}}
			}
			keys := make([]translationResultKey, len(m.Task.Results))
			for i, result := range m.Task.Results {
				keys[i] = translationResultKey{query: query, id: result.ServiceID}
			}
			return keys
		}
		ui.For(keys, func(key translationResultKey) translationResultKey { return key }, func(key translationResultKey) {
			m.resultCard(d, key.id, now, func() domain.ServiceResult {
				m.resultsView.Get()
				return m.translationResult(key.id)
			})
		})
	})
}

func (m *Model) translationResult(id string) domain.ServiceResult {
	t := m.messages()
	switch id {
	case "demo-zhipu":
		return domain.ServiceResult{ServiceID: id, ServiceName: t.ProviderName("zhipu", "智谱翻译"), State: "succeeded",
			Preferred: true, Output: &domain.Translation{Text: t.DemoZhipuResult}}
	case "demo-deepl":
		return domain.ServiceResult{ServiceID: id, ServiceName: "DeepL", State: "succeeded",
			Output: &domain.Translation{Text: "Design is not decoration. It makes complex things feel natural."}}
	case "task-error":
		if m.Task != nil {
			return domain.ServiceResult{ServiceID: id, ServiceName: "Glint", State: "failed", Error: m.Task.Error}
		}
	default:
		if m.Task != nil {
			index := slices.IndexFunc(m.Task.Results, func(result domain.ServiceResult) bool { return result.ServiceID == id })
			if index >= 0 {
				return m.Task.Results[index]
			}
		}
	}
	return domain.ServiceResult{ServiceID: id}
}

func (m *Model) translationResultsScroll(d design, children func()) {
	scroll := ui.ScrollView().Key("translation-results-scroll").Label(m.messages().ResultsLabel).
		Style(s.Width(s.Fill), s.Height(s.Fill)).TrackScroll(m.resultsScroll)
	showScroll := showScrollIndicator(scroll, d, &m.resultsScrollActivity)
	scroll.OnScroll(func(ui.ScrollEvent) bool {
		showScroll()
		return false
	})
	scroll.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(resultListGap), s.Padding(resultListPaddingY, 0)).Children(children)
	})
}

func (m *Model) translationServicePreviews(d design) {
	m.translationResultsScroll(d, func() {
		ui.Dynamic(func() {
			m.configView.Get()
			for _, service := range m.orderedTranslationServices() {
				m.servicePreviewCard(d, service)
			}
		})
	})
}

func (m *Model) servicePreviewCard(d design, service domain.ServiceInstance) {
	t := m.messages()
	name := service.Name
	if localized := t.ProviderName(string(service.ProviderID), service.Name); localized != "" {
		name = localized
	}
	row := ui.Row().Key("translation-service-preview-"+service.ID).
		Label("translation-service-preview-"+service.ID).
		Style(s.Width(s.Fill), s.Height(servicePreviewHeight), s.NoShrink(true), s.Padding(0, 12), s.Gap(8), s.Align(s.Center), s.Radius(12), s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border)).
		Style(servicePreviewTransition)
	applyCardElevation(row, d).Children(func() {
		providerMark(d, service.ProviderID, service.Name, 19)

		ui.Text(name).Style(s.FontSize(12.5), s.FontWeight(s.Weight(providerNameWeight)), s.TextColor(d.secondary))
		ui.Spacer()
	})
}

func (m *Model) resultPresentation(
	result domain.ServiceResult,
	now time.Time,
	d design,
) (string, []ui.Span, bool) {
	if result.Error != nil {
		return m.messages().FailureMessage(result.Error.Code, result.Error.Message), nil, false
	}
	stream := m.streams[result.ServiceID]
	if stream == nil {
		return m.localizedResultTarget(result), nil, false
	}
	ink := d.text
	reveal := stream.Reveal(now)
	spans := make([]ui.Span, len(reveal))
	for index, part := range reveal {
		alpha := max(float32(0.004), part.Alpha)
		spans[index] = ui.Span{Text: part.Text, Style: s.TextColor(ink.Alpha(alpha))}
	}
	return stream.VisibleText(now), spans, !stream.Settled(now)
}

func (m *Model) resultCard(d design, id string, now *ui.Signal[time.Time], result func() domain.ServiceResult) {
	layout := m.resultLayouts[id]
	open := ui.NewSignal(!layout.collapsed)
	cardHovered := ui.NewSignal(false)
	text := func() string { return m.localizedResultTextAt(result(), now.Get()) }
	spans := func() []ui.Span {
		value, reveal, _ := m.resultPresentation(result(), now.Get(), d)
		if len(reveal) > 0 {
			return reveal
		}
		return []ui.Span{{Text: value}}
	}
	copyable := func() bool {
		value := result()
		return value.State == "succeeded" && value.Output != nil && text() != ""
	}
	showResultActions := func() bool {
		if !copyable() {
			return false
		}
		if cardHovered.Get() {
			return true
		}
		speech := m.speechView.Get()
		return speech.key == "speak-"+id && speech.playing
	}
	failed := func() bool {
		return result().Error != nil
	}
	card := ui.Column().Key("translation-result-"+id).Label("translation-result-"+id).
		Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(resultCardPaddingY, 12), s.Gap(resultBodyGap), s.Radius(12),
			s.Overflow(s.Clip), s.Background(d.surface), s.BorderWidth(resultCardBorder), s.BorderColor(func() s.Color {
				value := result()
				if value.Error != nil {
					return d.errorText.Alpha(0.32)
				}
				return d.border
			})).OnHover(cardHovered.Set)
	applyCardElevation(card, d).Children(func() {
		var parts *ui.CollapsibleParts
		ui.Row().Style(s.Width(s.Fill), s.Height(resultHeaderHeight), s.Gap(4), s.Align(s.Center)).Children(func() {
			parts = ui.CollapsibleBase(open)
			header := parts.Trigger.Key("translation-result-toggle-"+id).Label("translation-result-toggle-"+id).
				Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(7), s.Align(s.Center), s.Radius(6),
					s.Cursor(s.CursorPointer), s.TextColor(d.muted), s.Hover(s.TextColor(d.text)), buttonMotion)
			header.OnChange(func() {
				layout.collapsed = !open.Peek()
				m.setResultLayout(id, layout)
			})
			header.Children(func() {
				providerID := m.providerIDForService(id)
				ui.DynamicOn(func() string { return result().ServiceName }, func(provider string) {
					providerMark(d, providerID, provider, 19)
				})
				ui.Text(func() string {
					name := result().ServiceName
					if providerID != "" {
						return m.messages().ProviderName(string(providerID), name)
					}
					return name
				}).Style(s.FontSize(12), s.FontWeight(560), s.TextColor(d.secondary))
				ui.Show(func() bool { return serviceActivityVisible(result().State) }, func() { activityDots(d, id, now) })
				ui.Spacer()
			})
			ui.Show(copyable, func() {
				slotWidth := float32(textActionSize)
				if m.OnSpeak != nil {
					slotWidth = 2*textActionSize + 2
				}
				ui.Row().Style(s.Width(slotWidth), s.Height(textActionSize), s.Gap(2), s.Justify(s.End), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.Show(showResultActions, func() {
						provider := ui.Untrack(func() string { return result().ServiceName })
						if m.OnSpeak != nil {
							messages := m.messages()
							m.speakButton(
								d,
								"speak-"+id,
								messages.SpeakTranslationLabel(provider),
								messages.PlayingTranslationLabel(provider),
								func() string {
									value := result()
									if value.Output == nil {
										return ""
									}
									return value.Output.Text
								},
								func() string {
									value := result()
									if value.Output != nil && value.Output.Target != "" {
										return value.Output.Target
									}
									if m.Task != nil && m.Task.Target != "" {
										return m.Task.Target
									}
									return m.TranslationLanguages().Target
								},
								textActionSize,
							)
						}
						m.copyButton(d, "copy-"+id, m.messages().CopyTranslationLabel(provider), func() string { return ui.Untrack(text) }, textActionSize)
					})
				})
			})
			ui.Show(failed, func() {
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.Dynamic(func() {
						value := result()
						if value.Error == nil {
							return
						}
						t := m.messages()
						if (value.Error.Code == "no_translation_service" || value.Error.Code == "ocr_unavailable") && m.OnOpenSettings != nil {
							btn := ui.ButtonBase().Key("error-open-settings-"+id).Label(t.OpenSettings).
								Style(s.Height(22), s.Padding(0, 8), s.Radius(6), s.Cursor(s.CursorPointer),
									s.Background(d.controlBg), s.BorderWidth(1), s.BorderColor(d.borderStrong),
									s.TextColor(d.text), s.Hover(s.Background(d.controlHover), s.BorderColor(d.controlBorderHover)),
									s.Pressed(s.Background(d.controlPressed), s.Scale(0.96)), buttonPressMotion)
							btn.Children(func() {
								ui.Text(t.OpenSettings).Style(s.FontSize(11), s.FontWeight(540))
							})
							btn.OnClick(func() { m.openSettings(SectionServices) })
							return
						}
						retryIconButton(d, "retry-"+id, t.Retry, textActionSize, m.retryTranslation)
					})
				})
			})
			chevronBtn := ui.ButtonBase().Key("translation-result-chevron-"+id).
				Style(s.Width(20), s.Height(20), s.Radius(5), s.Cursor(s.CursorPointer), s.TextColor(d.muted),
					s.Hover(s.TextColor(d.text)), buttonMotion)
			chevronBtn.OnClick(func() {
				next := !open.Peek()
				open.Set(next)
				layout.collapsed = !next
				m.setResultLayout(id, layout)
			})
			chevronBtn.Children(func() {
				ui.Icon(resultChevron).Style(s.Width(resultChevronSize), s.Height(resultChevronSize),
					s.When(open, s.Rotate(90)), ui.Animate(&ui.Transition{Animation: translationSpring, Pose: true}))
			})
		})
		ui.Show(func() bool {
			value := result()
			return (value.Error == nil && value.Output != nil && value.Output.Dictionary != nil) || text() != ""
		}, func() {
			parts.Panel(func(panel ui.Element) {
				panel.Style(s.Width(s.Fill), s.Gap(4),
					ui.Animate(&ui.Transition{Animation: translationSpring, Opacity: true, ExitDuration: -1}),
					s.Enter(s.Opacity(0)))
				ui.DynamicOn(func() *domain.DictionaryEntry {
					value := result()
					if value.Error != nil || value.Output == nil {
						return nil
					}
					return value.Output.Dictionary
				}, func(entry *domain.DictionaryEntry) {
					if entry != nil {
						m.dictionaryResultBody(d, id, entry)
						return
					}
					ui.Spans(spans).Style(s.Width(s.Fill), s.FontSize(13.5), s.FixedLineHeight(21), s.TextColor(func() s.Color {
						if result().Error != nil {
							return d.errorText
						}
						return d.text
					})).Selectable()
				})
				ui.Show(func() bool {
					speech := m.speechView.Get()
					return (speech.key == "speak-"+id || strings.HasPrefix(speech.key, "speak-dict-"+id+"-")) && speech.failed
				}, func() {
					ui.Text(m.messages().SpeechPlaybackFailed).Role(ui.RoleStatus).
						Style(s.FontSize(11), s.TextColor(d.errorText), s.SingleLine(true))
				})
				size := panel.Size()
				ui.Watch(func() float32 { return size.Get().Height }, func(height, _ float32) {
					if height > 0 {
						layout.expandedHeight = resultHeaderOnlyHeight + resultBodyGap + height
						m.setResultLayout(id, layout)
					}
				})
			})
		})
	})
}

func activityDots(d design, id string, now *ui.Signal[time.Time]) {
	ui.Row().Style(s.Gap(2.5), s.Align(s.Center), s.Height(12)).Children(func() {
		for index := 0; index < activityDotCount; index++ {
			label := "translation-activity-" + id + "-dot-" + string(rune('0'+index))
			ui.Box().Key(label).Label(label).Style(s.Width(activityDotSize), s.Height(activityDotSize), s.Radius(activityDotSize/2),
				s.Background(func() s.Color { alpha, _ := activityDotMotion(now.Get(), index); return d.activity.Alpha(alpha) }),
				s.Scale(func() float32 { _, scale := activityDotMotion(now.Get(), index); return scale }))
		}
	})
}

func serviceActivityVisible(state string) bool {
	return state == "queued" || state == "running" || state == "streaming"
}

func (m *Model) emptyTranslation(d design) {
	t := m.messages()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {

		badge := ui.Box().Style(s.Width(36), s.Height(36), s.Radius(10), s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border), s.Align(s.Center), s.Justify(s.Center))
		applyCardElevation(badge, d).Children(func() {

			ui.Icon(iconSwap).Style(s.Width(15), s.Height(15), s.TextColor(d.muted))
		})

		ui.Text(t.EmptyInputPrompt).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(d.secondary))
		hint := t.SelectionHint(m.shortcutDisplay(m.Config.Hotkeys.Selection))

		ui.Text(hint).Style(s.FontSize(11), s.TextColor(d.muted))
	})
}
