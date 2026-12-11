package workflow

import (
	"testing"

	"glint/internal/domain"
)

func TestSnapshotDeepCopiesOCRSummaryPointersWithoutImageBytes(t *testing.T) {
	bounds := domain.UnitRect{X: 0.1, Y: 0.2, Width: 0.3, Height: 0.4}
	confidence := 0.9
	source := domain.TaskSnapshot{
		OCR: &domain.OCRSummary{
			Text:        "text",
			ImageWidth:  320,
			ImageHeight: 240,
			Downscaled:  true,
			Blocks: []domain.OCRBlock{{
				Text:       "line",
				Bounds:     &bounds,
				Confidence: &confidence,
			}},
		},
	}
	coordinator := &Coordinator{current: &task{snapshot: source}}

	snapshot := coordinator.Snapshot()
	snapshot.OCR.Blocks[0].Bounds.X = 0.8
	*snapshot.OCR.Blocks[0].Confidence = 0.1

	if source.OCR.Blocks[0].Bounds.X != 0.1 ||
		*source.OCR.Blocks[0].Confidence != 0.9 ||
		snapshot.OCR.ImageWidth != 320 || !snapshot.OCR.Downscaled {
		t.Fatalf("snapshot mutation changed internal task: %+v", source.OCR)
	}
}
