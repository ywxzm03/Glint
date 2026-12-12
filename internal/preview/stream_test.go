package preview

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"glint/internal/domain"

	"github.com/egoist/mygo/ui"
)

func TestStreamingTextKeepsRapidDeltasWithoutLossOrDuplication(t *testing.T) {
	start := time.Unix(2, 0)
	stream := NewStreamingText()
	updates := []string{"流", "流式", "流式输", "流式输出", "流式输出会", "流式输出会逐渐稳定"}
	for index, update := range updates {
		stream.SetTarget(update, start.Add(time.Duration(index)*time.Millisecond))
	}
	stream.SetTarget(updates[len(updates)-1], start.Add(time.Second))

	if got := stream.VisibleText(start.Add(time.Second)); got != updates[len(updates)-1] {
		t.Fatalf("settled text = %q, want %q", got, updates[len(updates)-1])
	}
	if !stream.Settled(start.Add(time.Second)) {
		t.Fatal("stream should settle after the final word fade")
	}
}

func TestStreamingTextAppendsDeltasLikeFullTargetUpdates(t *testing.T) {
	start := time.Unix(2, 0)
	incremental := NewStreamingText()
	replaced := NewStreamingText()
	target := ""
	for index, delta := range []string{"Hel", "lo", " ", "世界", "。"} {
		at := start.Add(time.Duration(index) * time.Millisecond)
		incremental.AppendTarget(delta, at)
		target += delta
		replaced.SetTarget(target, at)
	}

	settled := start.Add(time.Second)
	if got, want := incremental.VisibleText(settled), replaced.VisibleText(settled); got != want {
		t.Fatalf("incremental text = %q, want %q", got, want)
	}
}

func TestModelAppliesStreamingDeltaWithoutReplacingTask(t *testing.T) {
	model := NewModel()
	now := time.Unix(20, 0)
	model.SetTask(&domain.TaskSnapshot{
		Ref:    domain.NewTaskRef("query"),
		Action: domain.InputTranslate,
		State:  "running",
		Phase:  "translate",
		Results: []domain.ServiceResult{{
			ServiceID: "zhipu", ServiceName: "智谱翻译", State: "queued",
		}},
	}, now)
	task := model.Task

	if !model.ApplyDelta("zhipu", "增量", now) {
		t.Fatal("streaming delta was not applied")
	}
	if model.Task != task {
		t.Fatal("streaming delta replaced the task snapshot")
	}
	if got := model.streams["zhipu"].VisibleText(now); got != "增量" {
		t.Fatalf("visible stream = %q", got)
	}
	result := model.Task.Results[0]
	if result.State != "streaming" {
		t.Fatalf("result = %+v", result)
	}
}

func TestStreamingTextUsesTheObservedWordFadeWindow(t *testing.T) {
	start := time.Unix(3, 0)
	stream := NewStreamingText()
	stream.SetTarget("one two", start)

	initial := stream.Reveal(start)
	if len(initial) == 0 || initial[0].Text != "one" || initial[0].Alpha != 0 {
		t.Fatalf("initial reveal = %+v, want the first word at alpha 0", initial)
	}
	half := stream.Reveal(start.Add(streamWordFade / 2))
	if len(half) == 0 || half[0].Alpha <= 0 || half[0].Alpha >= 1 {
		t.Fatalf("halfway alpha = %+v, want a value between 0 and 1", half)
	}
	settled := stream.Reveal(start.Add(streamWordFade + streamBurstTime))
	if settled[len(settled)-1].Alpha != 1 {
		t.Fatalf("final alpha = %.3f, want 1", settled[len(settled)-1].Alpha)
	}
}

func TestChineseRevealKeepsNaturalShortGroups(t *testing.T) {
	parts := splitRevealParts("安静的界面，让内容呼吸")
	if len(parts) > 6 {
		t.Fatalf("parts = %#v, want short phrases instead of one part per rune", parts)
	}
	if parts[0] != "安静的" || parts[2] != "，" {
		t.Fatalf("parts = %#v, want three-character pauses and separate punctuation", parts)
	}
}

func TestStreamingTextFadesLateCharactersInsteadOfExtendingAFadedWord(t *testing.T) {
	start := time.Unix(4, 0)
	stream := NewStreamingText()
	stream.SetTarget("hel", start)
	stream.SetTarget("hello", start.Add(streamWordFade+time.Millisecond))

	spans := stream.Reveal(start.Add(streamWordFade + time.Millisecond))
	if len(spans) != 2 || spans[1].Text != "lo" || spans[1].Alpha != 0 {
		t.Fatalf("late characters reveal = %+v, want a separate zero-alpha fade", spans)
	}
	if got := stream.VisibleText(start.Add(time.Second)); got != "hello" {
		t.Fatalf("settled text = %q, want hello", got)
	}
}

func TestTranslationViewProgressesFromPartialToCompleteText(t *testing.T) {
	model := NewModel()
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	tester.Frame()
	model.SetTask(taskSnapshot("stream-query", "Design feels natural"), tester.Now())
	tester.Frame()

	if tester.HasText("Design feels natural") {
		t.Fatal("the complete streamed sentence should not appear on the first frame")
	}
	if !tester.HasText("Design") {
		t.Fatal("the first streamed word should appear immediately")
	}
	tester.Advance(time.Second)
	if !tester.HasText("Design feels natural") {
		t.Fatal("the complete streamed sentence should appear after the fade window")
	}
}

func TestWindowHeightAnimatorMovesSmoothlyAndRetargets(t *testing.T) {
	start := time.Unix(4, 0)
	animator := NewWindowHeightAnimator(TranslationHeight, start)
	animator.SetTarget(420, start.Add(10*time.Millisecond))

	before := animator.Current()
	animator.Advance(start.Add(40 * time.Millisecond))
	first := animator.Current()
	animator.SetTarget(500, start.Add(50*time.Millisecond))
	animator.Advance(start.Add(64 * time.Millisecond))
	second := animator.Current()
	animator.Advance(start.Add(80 * time.Millisecond))
	third := animator.Current()

	if first <= before || first >= 420 {
		t.Fatalf("height after first advance = %.1f, want a value between %.1f and 420", first, before)
	}
	if second <= first || third < second {
		t.Fatalf("retargeted height sequence = %.1f, %.1f, %.1f; want continued upward motion", first, second, third)
	}
	animator.Advance(start.Add(time.Second))
	if got := animator.Current(); got < 499.5 {
		t.Fatalf("settled height = %.1f, want about 500", got)
	}
}

func TestActivityDotsMoveABrightnessWaveLeftToRight(t *testing.T) {
	if activityDotCount != 5 {
		t.Fatalf("activity dot count = %d, want five compact dots", activityDotCount)
	}
	start := time.Unix(0, 0)
	brightest := func(at time.Time) int {
		best := 0
		bestAlpha := float32(-1)
		for index := 0; index < activityDotCount; index++ {
			alpha, _ := activityDotMotion(at, index)
			if alpha > bestAlpha {
				best = index
				bestAlpha = alpha
			}
		}
		return best
	}

	if got := brightest(start); got != 0 {
		t.Fatalf("brightest dot at cycle start = %d, want 0", got)
	}
	if got := brightest(start.Add(activityDotPeriod / 2)); got != 2 {
		t.Fatalf("brightest dot halfway through the cycle = %d, want 2", got)
	}
	if got := brightest(start.Add(activityDotPeriod - 10*time.Millisecond)); got != 4 {
		t.Fatalf("brightest dot near cycle end = %d, want 4", got)
	}
	startAlpha, _ := activityDotMotion(start, 0)
	loopedAlpha, _ := activityDotMotion(start.Add(activityDotPeriod), 0)
	if absFloat(loopedAlpha-startAlpha) > 0.001 {
		t.Fatalf("looped dot alpha = %.3f, want cycle start %.3f", loopedAlpha, startAlpha)
	}
}

func TestActivityDotsUseASmoothSizeWaveWithoutLift(t *testing.T) {
	start := time.Unix(0, 0)
	var minScale, maxScale float32
	minScale = 10
	for offset := time.Duration(0); offset < activityDotPeriod; offset += 10 * time.Millisecond {
		for index := 0; index < activityDotCount; index++ {
			_, scale := activityDotMotion(start.Add(offset), index)
			minScale = min(minScale, scale)
			maxScale = max(maxScale, scale)
		}
	}
	if minScale > 0.66 {
		t.Fatalf("minimum activity scale = %.2f, want a visible contraction", minScale)
	}
	if maxScale < 1.2 {
		t.Fatalf("maximum activity scale = %.2f, want a visible growth", maxScale)
	}
}

func TestActivityDotsUseASubtleCompactSize(t *testing.T) {
	if activityDotSize < 4.5 {
		t.Fatalf("activity dot size = %.1f, want at least 4.5", activityDotSize)
	}
	if activityDotSize >= 6 {
		t.Fatalf("activity dot size = %.1f, want smaller than 6", activityDotSize)
	}
}

func TestTranslationViewShowsActivityDotsWithoutPlaceholderText(t *testing.T) {
	model := NewModel()
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "running",
		Phase:  "translate",
		Results: []domain.ServiceResult{
			{ServiceID: "zhipu", ServiceName: "智谱翻译", State: "queued"},
		},
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()

	for dot := 0; dot < activityDotCount; dot++ {
		if _, ok := tester.Find(fmt.Sprintf("translation-activity-zhipu-dot-%d", dot)); !ok {
			t.Fatalf("activity dot %d is missing", dot)
		}
	}
	if tester.HasText("正在翻译…") {
		t.Fatal("activity dots should replace the textual loading placeholder")
	}
}

func TestTranslationViewAnimatesQueuedAndStreamingProviders(t *testing.T) {
	for _, state := range []string{"queued", "streaming"} {
		t.Run(state, func(t *testing.T) {
			model := NewModel()
			model.Task = &domain.TaskSnapshot{
				Action: domain.InputTranslate,
				State:  "running",
				Phase:  "translate",
				Results: []domain.ServiceResult{
					{ServiceID: "zhipu", ServiceName: "智谱翻译", State: state, PartialText: "正在返回"},
				},
			}
			tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationHeight)
			tester.Frame()
			for dot := 0; dot < activityDotCount; dot++ {
				if _, ok := tester.Find(fmt.Sprintf("translation-activity-zhipu-dot-%d", dot)); !ok {
					t.Fatalf("%s activity dot %d is missing", state, dot)
				}
			}
		})
	}
}

func TestTranslationViewKeepsActivityDotsWhilePartialTextStreams(t *testing.T) {
	model := NewModel()
	model.SetTask(taskSnapshot("streaming-query", "Translation is still arriving"), time.Unix(8, 0))
	model.Task.Results[0].State = "streaming"
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()

	if !tester.HasText("Translation") {
		t.Fatal("partial streamed text should be visible")
	}
	for dot := 0; dot < activityDotCount; dot++ {
		if _, ok := tester.Find(fmt.Sprintf("translation-activity-zhipu-dot-%d", dot)); !ok {
			t.Fatalf("activity dot %d should remain visible while text streams", dot)
		}
	}
}

func TestTranslationResultHeaderUsesReadableTypeAndCollapses(t *testing.T) {
	if resultChevronSize != 19 || servicePreviewChevronSize != 19 {
		t.Fatalf("result chevron = %d, service preview chevron = %d, want both at 19",
			resultChevronSize, servicePreviewChevronSize)
	}
	model := NewModel()
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "done",
		Results: []domain.ServiceResult{
			{
				ServiceID: "deepl", ServiceName: "DeepL", State: "succeeded",
				Output: &domain.Translation{Text: "Translated text"},
			},
		},
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	tester.Frame()

	header, ok := tester.Find("translation-result-toggle-deepl")
	if !ok {
		t.Fatal("result header toggle is missing")
	}
	if header.H < 25 || header.H > 26.5 {
		t.Fatalf("result header height = %.1f, want the compact 26pt row", header.H)
	}
	expanded, ok := tester.Find("translation-result-deepl")
	if !ok {
		t.Fatal("expanded result card is missing")
	}
	if !tester.HasText("Translated text") {
		t.Fatal("results should be expanded by default")
	}

	if err := tester.Click("translation-result-toggle-deepl"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	collapsed, ok := tester.Find("translation-result-deepl")
	if !ok {
		t.Fatal("collapsed result card is missing")
	}
	if tester.HasText("Translated text") {
		t.Fatal("collapsed result still shows its translation")
	}
	if collapsed.H >= expanded.H {
		t.Fatalf("collapsed card height = %.1f, expanded = %.1f; want a shorter card", collapsed.H, expanded.H)
	}
	if collapsed.H > 42.5 {
		t.Fatalf("collapsed card height = %.1f, want at most 42", collapsed.H)
	}

	if err := tester.Click("translation-result-toggle-deepl"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	if !tester.HasText("Translated text") {
		t.Fatal("expanded result does not show its translation again")
	}
}

func TestExpandedResultCardContainsItsEntireText(t *testing.T) {
	model := NewModel()
	text := strings.Repeat("美丽的日落渐渐沉入地平线，天空染上柔和的金色。远处海面泛着微光，世界变得安静而温暖。", 12)
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "done",
		Results: []domain.ServiceResult{
			{
				ServiceID: "deepl", ServiceName: "DeepL", State: "succeeded",
				Output: &domain.Translation{Text: text},
			},
		},
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	tester.Frame()
	tester.Frame()

	card, ok := tester.Find("translation-result-deepl")
	if !ok {
		t.Fatal("result card is missing")
	}
	content, ok := tester.Find(text)
	if !ok {
		t.Fatal("result text is missing")
	}
	if content.Y+content.H > card.Y+card.H {
		t.Fatalf("result text bottom = %.1f, card bottom = %.1f; text overflows into the next provider",
			content.Y+content.H, card.Y+card.H)
	}
}

func TestFinishedResultCopiesFromItsFooter(t *testing.T) {
	model := NewModel()
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "done",
		Results: []domain.ServiceResult{
			{
				ServiceID: "deepl", ServiceName: "DeepL", State: "succeeded",
				Output: &domain.Translation{Text: "Finished translation"},
			},
		},
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	tester.SetClipboard("before")
	tester.Frame()
	if err := tester.Click("复制 DeepL 译文"); err != nil {
		t.Fatal(err)
	}
	if got := tester.Clipboard(); got != "Finished translation" {
		t.Fatalf("clipboard = %q, want finished translation", got)
	}
	if tester.HasText("已复制") {
		t.Fatal("copying should not add a toast that can disturb the translation panel")
	}
}

func TestFinishedResultTextIsSelectable(t *testing.T) {
	model := NewModel()
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "done",
		Results: []domain.ServiceResult{
			{
				ServiceID: "deepl", ServiceName: "DeepL", State: "succeeded",
				Output: &domain.Translation{Text: "Finished translation"},
			},
		},
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	tester.SetClipboard("")
	tester.Frame()
	if err := tester.Click("Finished translation"); err != nil {
		t.Fatal(err)
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Key(ui.Cmd, ui.KeyC)
	if got := tester.Clipboard(); got != "Finished translation" {
		t.Fatalf("clipboard = %q, want the selected translation", got)
	}
}

func TestFinishedResultSpeaksFromItsFooter(t *testing.T) {
	model := NewModel()
	var spokenText, spokenLanguage string
	model.OnSpeak = func(text, language string, _ func(), _ func(error)) {
		spokenText = text
		spokenLanguage = language
	}
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "done",
		Results: []domain.ServiceResult{
			{
				ServiceID: "deepl", ServiceName: "DeepL", State: "succeeded",
				Output: &domain.Translation{Text: "完成后的译文", Target: "ja"},
			},
		},
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	tester.Frame()

	speak, ok := tester.AccessByRole(ui.RoleButton, "朗读 DeepL 译文")
	if !ok {
		t.Fatal("the translation speak action is missing")
	}
	copyAction, ok := tester.AccessByRole(ui.RoleButton, "复制 DeepL 译文")
	if !ok {
		t.Fatal("the translation copy action is missing")
	}
	if speak.Bounds.X >= copyAction.Bounds.X {
		t.Fatalf("speak bounds = %+v, copy bounds = %+v; want speak on the left", speak.Bounds, copyAction.Bounds)
	}
	if err := tester.Click("朗读 DeepL 译文"); err != nil {
		t.Fatal(err)
	}
	if spokenText != "完成后的译文" || spokenLanguage != "ja" {
		t.Fatalf("spoken text/language = %q/%q", spokenText, spokenLanguage)
	}
}

func TestResultSpeechIndicatorFollowsPlayback(t *testing.T) {
	model := NewModel()
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "done",
		Results: []domain.ServiceResult{
			{ServiceID: "deepl", ServiceName: "DeepL", State: "succeeded", Output: &domain.Translation{Text: "First translation"}},
			{ServiceID: "zhipu", ServiceName: "智谱翻译", State: "succeeded", Output: &domain.Translation{Text: "Second translation"}},
		},
	}
	var started func()
	var finished func(error)
	model.OnSpeak = func(_, _ string, onStart func(), onFinish func(error)) {
		started, finished = onStart, onFinish
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	defer tester.Close()

	if err := tester.Click("朗读 DeepL 译文"); err != nil {
		t.Fatal(err)
	}
	if started == nil || finished == nil {
		t.Fatal("clicking the speaker did not request playback")
	}
	if _, ok := tester.Find("正在朗读 DeepL 译文"); ok {
		t.Fatal("the indicator should wait for playback to start")
	}
	started()
	tester.Frame()
	if _, ok := tester.Find("正在朗读 DeepL 译文"); !ok {
		t.Fatal("the active speaker should indicate playback")
	}
	previousFinish := finished

	if err := tester.Click("朗读 智谱翻译 译文"); err != nil {
		t.Fatal(err)
	}
	started()
	previousFinish(nil)
	tester.Frame()
	if _, ok := tester.Find("正在朗读 智谱翻译 译文"); !ok {
		t.Fatal("the previous request ended the new playback indicator")
	}
	finished(fmt.Errorf("speech backend failed"))
	tester.Frame()
	if _, ok := tester.Find("朗读 智谱翻译 译文"); !ok {
		t.Fatal("the active speaker should return to idle after failure")
	}
	if !tester.HasText("无法播放译文") {
		t.Fatal("a playback failure should be visible in the result footer")
	}
	if err := tester.Click("朗读 智谱翻译 译文"); err != nil {
		t.Fatal(err)
	}
	started()
	finished(nil)
	tester.Frame()
	if _, ok := tester.Find("朗读 智谱翻译 译文"); !ok || tester.HasText("无法播放译文") {
		t.Fatal("a successful retry should return to idle and clear the error")
	}
}

func TestStreamingResultHasNoCopyAction(t *testing.T) {
	model := NewModel()
	model.OnSpeak = func(string, string, func(), func(error)) {}
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "running",
		Results: []domain.ServiceResult{
			{ServiceID: "deepl", ServiceName: "DeepL", State: "streaming", PartialText: "Still arriving"},
		},
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	tester.Frame()
	if _, ok := tester.Find("复制 DeepL 译文"); ok {
		t.Fatal("streaming result should not offer copy before completion")
	}
	if _, ok := tester.Find("朗读 DeepL 译文"); ok {
		t.Fatal("streaming result should not offer speech before completion")
	}
}

func TestTranslationViewPreviewsEnabledServicesBeforeQuery(t *testing.T) {
	model := NewModel()
	model.Config.Services = []domain.ServiceInstance{
		{ID: "deepl", ProviderID: domain.ProviderDeepL, Name: "DeepL", Enabled: true},
		{ID: "zhipu", ProviderID: domain.ProviderZhipu, Name: "智谱翻译", Enabled: true},
		{ID: "disabled", ProviderID: domain.ProviderDeepL, Name: "停用服务", Enabled: false},
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	tester.Frame()
	tester.Frame()

	last, ok := tester.Find("translation-service-preview-zhipu")
	if !ok {
		t.Fatal("enabled service preview is missing")
	}
	if tester.HasText("停用服务") {
		t.Fatal("disabled translation service should not appear in the initial preview")
	}
	height := model.TranslationWindowHeight(tester.Now())
	if absFloat(float32(height)-(last.Y+last.H)) > 12.5 {
		t.Fatalf("translation window height = %d, last service bottom = %.1f; want only the normal bottom inset",
			height, last.Y+last.H)
	}
}

func TestTranslationComposerHasNoPlaceholder(t *testing.T) {
	model := NewModel()
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()
	if tester.HasText("输入或粘贴需要翻译的文字") {
		t.Fatal("translation composer should not render placeholder text")
	}
}

func TestFirstResultHeaderStaysFixedWhenTranslationWindowGrows(t *testing.T) {
	model := NewModel()
	text := "Short response"
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "running",
		Results: []domain.ServiceResult{
			{ServiceID: "deepl", ServiceName: "DeepL", State: "running", PartialText: text},
		},
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationHeight)
	tester.Frame()
	before, ok := tester.Find("translation-result-deepl")
	if !ok {
		t.Fatal("DeepL result is missing")
	}

	model.Task.Results[0].PartialText = strings.Repeat("Streaming output stays below the fixed top edge. ", 30)
	tester.Resize(TranslationWidth, TranslationMaxHeight)
	tester.Frame()
	after, ok := tester.Find("translation-result-deepl")
	if !ok {
		t.Fatal("DeepL result disappeared after resizing")
	}
	if absFloat(after.Y-before.Y) > 0.5 {
		t.Fatalf("first result moved from y %.1f to %.1f when the window grew", before.Y, after.Y)
	}
}

func TestCollapsingAResultReducesTheTranslationWindowHeight(t *testing.T) {
	model := NewModel()
	resizes := 0
	model.OnLayoutResize = func() {
		resizes++
	}
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "done",
		Results: []domain.ServiceResult{
			{
				ServiceID: "deepl", ServiceName: "DeepL", State: "succeeded",
				Output: &domain.Translation{Text: strings.Repeat("Long translated content. ", 80)},
			},
		},
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	tester.Frame()
	expandedHeight := model.TranslationWindowHeight(tester.Now())
	resizesBeforeCollapse := resizes

	if err := tester.Click("translation-result-toggle-deepl"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	collapsedHeight := model.TranslationWindowHeight(tester.Now())
	if collapsedHeight >= expandedHeight {
		t.Fatalf("collapsed window height = %d, expanded = %d; want a shorter window", collapsedHeight, expandedHeight)
	}
	if resizes <= resizesBeforeCollapse {
		t.Fatal("collapse did not request a window resize")
	}
	resizesBeforeExpand := resizes

	if err := tester.Click("translation-result-toggle-deepl"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	if resizes <= resizesBeforeExpand {
		t.Fatal("expand did not request a window resize")
	}
}

func TestTogglingAResultKeepsOtherTranslationControlsIntact(t *testing.T) {
	model := NewModel()
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "done",
		Results: []domain.ServiceResult{
			{
				ServiceID: "deepl", ServiceName: "DeepL", State: "succeeded",
				Output: &domain.Translation{Text: strings.Repeat("Long translated content. ", 16)},
			},
			{
				ServiceID: "zhipu", ServiceName: "智谱翻译", State: "succeeded",
				Output: &domain.Translation{Text: "Sibling translation"},
			},
		},
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	tester.Frame()
	tester.Frame()
	startHeight := model.TranslationWindowHeight(tester.Now())
	tester.Resize(TranslationWidth, float32(startHeight))
	fixed := []string{"translation-input-shell", "源语言", "目标语言", "translation-result-toggle-deepl"}
	labels := append(fixed, "translation-result-toggle-zhipu", "Sibling translation", "复制 智谱翻译 译文")
	baseline := make(map[string]ui.Rect, len(labels))
	for _, label := range labels {
		bounds, ok := tester.Find(label)
		if !ok || bounds.W <= 0 || bounds.H <= 0 {
			t.Fatalf("%q is not visible at the start of the test: %+v", label, bounds)
		}
		baseline[label] = bounds
	}
	animator := NewWindowHeightAnimator(startHeight, tester.Now())
	for _, action := range []string{"collapse", "expand"} {
		if err := tester.Click("translation-result-toggle-deepl"); err != nil {
			t.Fatal(err)
		}
		for elapsed := 16 * time.Millisecond; elapsed <= 600*time.Millisecond; elapsed += 16 * time.Millisecond {
			tester.Advance(16 * time.Millisecond)
			animator.SetTarget(model.TranslationWindowHeight(tester.Now()), tester.Now())
			animator.Advance(tester.Now())
			tester.Resize(TranslationWidth, float32(math.Round(animator.Current())))
			for _, label := range labels {
				got, ok := tester.Find(label)
				want := baseline[label]
				if !ok || absFloat(got.X-want.X) > 0.5 || absFloat(got.W-want.W) > 0.5 || absFloat(got.H-want.H) > 0.5 {
					t.Fatalf("%s at %s resized or clipped %q: before %+v, after %+v", action, elapsed, label, want, got)
				}
			}
			for _, label := range fixed {
				if got, _ := tester.Find(label); absFloat(got.Y-baseline[label].Y) > 0.5 {
					t.Fatalf("%s at %s moved %q vertically: before %+v, after %+v", action, elapsed, label, baseline[label], got)
				}
			}
		}
	}
}

func TestCollapsedResultsDetermineTheTranslationWindowBottom(t *testing.T) {
	model := NewModel()
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "done",
		Results: []domain.ServiceResult{
			{
				ServiceID: "deepl", ServiceName: "DeepL", State: "succeeded",
				Output: &domain.Translation{Text: strings.Repeat("Long translated content. ", 30)},
			},
			{
				ServiceID: "zhipu", ServiceName: "智谱翻译", State: "succeeded",
				Output: &domain.Translation{Text: strings.Repeat("长译文会占用更多空间。", 30)},
			},
		},
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	tester.Frame()
	for _, id := range []string{"deepl", "zhipu"} {
		if err := tester.Click("translation-result-toggle-" + id); err != nil {
			t.Fatal(err)
		}
		tester.Advance(400 * time.Millisecond)
		tester.Frame()
	}

	last, ok := tester.Find("translation-result-zhipu")
	if !ok {
		t.Fatal("last collapsed result is missing")
	}
	bottom := last.Y + last.H
	height := model.TranslationWindowHeight(tester.Now())
	if absFloat(float32(height)-bottom) > 12.5 {
		t.Fatalf("translation window height = %d, last result bottom = %.1f; want only the normal bottom inset", height, bottom)
	}
}

func TestTranslationScrollbarsStayHiddenUntilTheirContainerScrolls(t *testing.T) {
	model := NewModel()
	model.Draft = strings.Repeat("composer line\n", 20)
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "running",
		Results: []domain.ServiceResult{
			{ServiceID: "deepl", ServiceName: "DeepL", State: "running", PartialText: strings.Repeat("result line\n", 60)},
		},
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	tester.Frame()
	if model.composerScrollActivity.VisibleAt(tester.Now()) {
		t.Fatal("composer scrollbar appeared before scrolling")
	}
	if model.resultsScrollActivity.VisibleAt(tester.Now()) {
		t.Fatal("result scrollbar appeared before scrolling")
	}

	tester.Scroll(ui.Point{X: 100, Y: 100}, 0, 20)
	if !model.composerScrollActivity.VisibleAt(tester.Now()) {
		t.Fatal("composer scrollbar did not appear while scrolling")
	}
	if model.resultsScrollActivity.VisibleAt(tester.Now()) {
		t.Fatal("scrolling the composer should leave the result scrollbar hidden")
	}

	tester.Scroll(ui.Point{X: TranslationWidth / 2, Y: 300}, 0, 20)
	if !model.resultsScrollActivity.VisibleAt(tester.Now()) {
		t.Fatal("result scrollbar did not appear while scrolling")
	}
	tester.Advance(scrollIndicatorLifetime)
	if model.composerScrollActivity.VisibleAt(tester.Now()) ||
		model.resultsScrollActivity.VisibleAt(tester.Now()) {
		t.Fatal("scrollbars did not hide after 10ms without scrolling")
	}
}

func TestTranslationResultsStayAnchoredToTheTopWhileStreaming(t *testing.T) {
	model := NewModel()
	longText := strings.Repeat("流式结果会持续增长，并且超过窗口最大高度后可以滚动。", 100)
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	tester.Frame()
	model.SetTask(taskSnapshot("anchor-query", longText), tester.Now())
	tester.Advance(time.Second)
	tester.Frame()
	if model.resultsScroll.MaxY() <= 0 {
		t.Fatal("long result should overflow its scroll viewport")
	}
	if model.resultsScroll.Y() != 0 {
		t.Fatalf("streaming result scroll Y = %.1f, want the first provider anchored at the top", model.resultsScroll.Y())
	}

	tester.Advance(time.Second)
	model.SetTask(taskSnapshot("anchor-query", longText+strings.Repeat("继续输出。", 60)), tester.Now())
	tester.Advance(time.Second)
	tester.Frame()
	if model.resultsScroll.Y() != 0 {
		t.Fatalf("streaming moved the first provider to scroll Y %.1f", model.resultsScroll.Y())
	}

	tester.Wheel(ui.Point{X: TranslationWidth / 2, Y: 300}, 0, 40, false, 0)
	tester.Advance(16 * time.Millisecond)
	tester.Frame()
	if model.resultsScroll.Y() <= 0 {
		t.Fatalf("manual scroll did not move the result content, Y = %.1f", model.resultsScroll.Y())
	}
}

func TestSetTaskStartsANewStreamGeneration(t *testing.T) {
	model := NewModel()
	now := time.Unix(5, 0)
	model.SetTask(taskSnapshot("query-one", "first service response"), now)
	model.SetTask(taskSnapshot("query-two", "second response"), now.Add(time.Second))

	if model.streams == nil {
		t.Fatal("model should keep stream state")
	}
	if len(model.streams) != 1 {
		t.Fatalf("stream count = %d, want only the current query", len(model.streams))
	}
}

func TestConcurrentServiceStreamsKeepIndependentText(t *testing.T) {
	model := NewModel()
	now := time.Unix(9, 0)
	model.SetTask(&domain.TaskSnapshot{
		Ref:    domain.NewTaskRef("parallel-query"),
		Action: domain.InputTranslate,
		State:  "running",
		Results: []domain.ServiceResult{
			{ServiceID: "deepl", ServiceName: "DeepL", State: "streaming", PartialText: "first"},
			{ServiceID: "zhipu", ServiceName: "智谱翻译", State: "streaming", PartialText: "first"},
		},
	}, now)
	model.SetTask(&domain.TaskSnapshot{
		Ref:    domain.NewTaskRef("parallel-query"),
		Action: domain.InputTranslate,
		State:  "running",
		Results: []domain.ServiceResult{
			{ServiceID: "deepl", ServiceName: "DeepL", State: "streaming", PartialText: "first provider"},
			{ServiceID: "zhipu", ServiceName: "智谱翻译", State: "streaming", PartialText: "first provider second"},
		},
	}, now.Add(time.Millisecond))

	settled := now.Add(time.Second)
	if got := model.streams["deepl"].VisibleText(settled); got != "first provider" {
		t.Fatalf("DeepL stream = %q", got)
	}
	if got := model.streams["zhipu"].VisibleText(settled); got != "first provider second" {
		t.Fatalf("智谱 stream = %q", got)
	}
}

func TestResultRowsStayAnchoredWhileConcurrentServicesGrow(t *testing.T) {
	model := NewModel()
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "running",
		Results: []domain.ServiceResult{
			{ServiceID: "deepl", ServiceName: "DeepL", State: "succeeded", Output: &domain.Translation{Text: "Short"}},
			{ServiceID: "zhipu", ServiceName: "智谱翻译", State: "queued"},
		},
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	tester.Frame()
	deepl, ok := tester.Find("translation-result-deepl")
	if !ok {
		t.Fatal("DeepL result is missing")
	}

	model.Task.Results[0].Output = &domain.Translation{Text: strings.Repeat("Longer output stays below a fixed top edge. ", 12)}
	model.Task.Results[1] = domain.ServiceResult{
		ServiceID: "zhipu", ServiceName: "智谱翻译", State: "succeeded",
		Output: &domain.Translation{Text: strings.Repeat("并行服务各自增长。", 18)},
	}
	tester.Frame()
	updated, ok := tester.Find("translation-result-deepl")
	if !ok {
		t.Fatal("updated DeepL result is missing")
	}
	zhipu, ok := tester.Find("translation-result-zhipu")
	if !ok {
		t.Fatal("智谱 result is missing")
	}
	if absFloat(updated.Y-deepl.Y) > 0.5 {
		t.Fatalf("DeepL result moved from y %.1f to %.1f while its content grew", deepl.Y, updated.Y)
	}
	if zhipu.Y <= updated.Y {
		t.Fatalf("智谱 result y = %.1f, want below DeepL y %.1f", zhipu.Y, updated.Y)
	}
}

func TestTaskErrorDeterminesTranslationWindowBottom(t *testing.T) {
	model := NewModel()
	model.Task = &domain.TaskSnapshot{
		Action: domain.SelectionTranslate,
		State:  "failed",
		Error:  &domain.Failure{Message: "请在系统设置中授予权限"},
	}
	tester := newTimedTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	tester.Frame()
	tester.Frame()

	card, ok := tester.Find("translation-result-task-error")
	if !ok {
		t.Fatal("task error card is missing")
	}
	height := model.TranslationWindowHeight(tester.Now())
	if absFloat(float32(height)-(card.Y+card.H)) > 12.5 {
		t.Fatalf("translation window height = %d, error card bottom = %.1f; want tight bottom inset",
			height, card.Y+card.H)
	}
}

func TestStreamingTextFoldsSettledPrefixIntoSingleSpan(t *testing.T) {
	start := time.Unix(10, 0)
	stream := NewStreamingText()
	text := strings.Repeat("word ", 200)
	stream.SetTarget(text, start)

	settledAt := start.Add(time.Second)
	spans := stream.Reveal(settledAt)
	if len(spans) != 1 || spans[0].Text != text || spans[0].Alpha != 1 {
		t.Fatalf("settled spans count = %d, want 1 folded span with alpha 1", len(spans))
	}
	if got := stream.VisibleText(settledAt); got != text {
		t.Fatalf("VisibleText = %q, want %q", got, text)
	}

	// Appending a fresh delta after settlement keeps the settled prefix folded as 1 span + active tail.
	appendAt := settledAt.Add(time.Millisecond)
	stream.AppendTarget("tail", appendAt)
	active := stream.Reveal(appendAt)
	if len(active) != 2 || active[0].Text != text || active[0].Alpha != 1 || active[1].Text != "tail" || active[1].Alpha != 0 {
		t.Fatalf("active spans after append = %+v", active)
	}
	if got := stream.VisibleText(appendAt); got != text+"tail" {
		t.Fatalf("VisibleText after append = %q, want %q", got, text+"tail")
	}
}

func TestModelStopsTranslationAnimationWhenHidden(t *testing.T) {
	model := NewModel()
	now := time.Unix(15, 0)
	model.SetTask(taskSnapshot("hide-query", "Streaming text"), now)
	if !model.translationAnimating(now) {
		t.Fatal("visible translation should animate while streaming")
	}
	model.SetTranslationVisible(false)
	if model.translationAnimating(now) {
		t.Fatal("hidden translation should not animate")
	}
	model.SetTranslationVisible(true)
	if !model.translationAnimating(now) {
		t.Fatal("shown translation should resume animation while unsettled")
	}
}

func TestProviderIconsAre128pxAndFallbackSVGIsCached(t *testing.T) {
	for _, name := range []string{"智谱翻译", "火山 OCR", "DeepL"} {
		bm := previewProviderIcon(name)
		if bm == nil {
			t.Fatalf("missing bitmap for %q", name)
		}
		w, h := bm.Size()
		if w != 128 || h != 128 {
			t.Fatalf("%q icon size = %dx%d, want 128x128", name, w, h)
		}
	}
	first := providerVisualFor("unknown-a")
	second := providerVisualFor("unknown-b")
	if first == nil || first != second {
		t.Fatal("providerVisualFor should reuse a cached fallback SVG")
	}
}

func taskSnapshot(queryID, text string) *domain.TaskSnapshot {
	return &domain.TaskSnapshot{
		Ref:    domain.NewTaskRef(queryID),
		Action: domain.InputTranslate,
		State:  "running",
		Phase:  "translate",
		Results: []domain.ServiceResult{
			{
				ServiceID:   "zhipu",
				ServiceName: "智谱翻译",
				State:       "running",
				PartialText: text,
			},
		},
	}
}

type timedTester struct {
	*ui.Tester
	Now func() time.Time
}

func newTimedTester(view func(), width, height float32) *timedTester {
	tester := &timedTester{}
	tester.Tester = ui.NewTester(func() {
		tester.Now = ui.Current().Now
		view()
	}, width, height)
	return tester
}
