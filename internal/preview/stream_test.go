package preview

import (
	"fmt"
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
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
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

func TestActivityDotsPulseInSequence(t *testing.T) {
	if activityDotCount != 2 {
		t.Fatalf("activity dot count = %d, want the two-dot Bob transition", activityDotCount)
	}
	start := time.Unix(0, 0)
	first := activityDotAlpha(start, 0)
	second := activityDotAlpha(start, 1)
	if first <= second {
		t.Fatalf("first dot alpha = %.2f, second = %.2f; want a sequential pulse", first, second)
	}
	if got := activityDotAlpha(start.Add(activityDotStagger), 1); got < second {
		t.Fatalf("second dot alpha = %.2f after its pulse began, want at least %.2f", got, second)
	}
	if got := activityDotAlpha(start.Add(activityDotPeriod), 0); absFloat(got-first) > 0.02 {
		t.Fatalf("first dot alpha after one period = %.2f, want %.2f", got, first)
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
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationHeight)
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
			tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationHeight)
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
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationHeight)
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

func TestTranslationResultsStopFollowingAfterTheUserScrollsUp(t *testing.T) {
	model := NewModel()
	longText := strings.Repeat("流式结果会持续增长，并且超过窗口最大高度后可以滚动。", 100)
	model.Task = &domain.TaskSnapshot{
		Action: domain.InputTranslate,
		State:  "running",
		Phase:  "translate",
		Results: []domain.ServiceResult{
			{ServiceID: "zhipu", ServiceName: "智谱翻译", State: "running", PartialText: longText},
		},
	}
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
	tester.Frame()
	if model.resultsScroll.MaxY <= 0 {
		t.Fatal("long result should overflow its scroll viewport")
	}

	tester.Wheel(TranslationWidth/2, 300, 0, -40)
	tester.Advance(16 * time.Millisecond)
	tester.Frame()
	if model.resultsFollow {
		t.Fatal("scrolling away from the result end should stop automatic following")
	}
	if model.resultsScroll.Y >= model.resultsScroll.MaxY {
		t.Fatalf("result scroll Y = %.1f after the user moved up, max = %.1f", model.resultsScroll.Y, model.resultsScroll.MaxY)
	}

	tester.Wheel(TranslationWidth/2, 300, 0, model.resultsScroll.MaxY+40)
	tester.Advance(16 * time.Millisecond)
	tester.Frame()
	if !model.resultsFollow {
		t.Fatal("scrolling back to the result end should resume automatic following")
	}
	if model.resultsScroll.Y+1 < model.resultsScroll.MaxY {
		t.Fatalf("resumed result scroll Y = %.1f, max = %.1f", model.resultsScroll.Y, model.resultsScroll.MaxY)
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
	tester := ui.NewTester(model.TranslationView, TranslationWidth, TranslationMaxHeight)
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
