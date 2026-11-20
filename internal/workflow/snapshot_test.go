package workflow

import (
	"testing"

	"glint/internal/domain"
)

func TestSnapshotDeepCopiesOCRPointersAndBytes(t *testing.T) {
	bounds := domain.UnitRect{X: 0.1, Y: 0.2, Width: 0.3, Height: 0.4}
	confidence := 0.9
	source := domain.TaskSnapshot{
		OCR: &domain.OCRResult{
			Image: domain.Image{PNG: []byte{1, 2, 3}},
			Text:  "text",
			Blocks: []domain.OCRBlock{{
				Text:       "line",
				Bounds:     &bounds,
				Confidence: &confidence,
			}},
		},
	}
	coordinator := &Coordinator{current: &task{snapshot: source}}

	snapshot := coordinator.Snapshot()
	snapshot.OCR.Image.PNG[0] = 9
	snapshot.OCR.Blocks[0].Bounds.X = 0.8
	*snapshot.OCR.Blocks[0].Confidence = 0.1

	if source.OCR.Image.PNG[0] != 1 ||
		source.OCR.Blocks[0].Bounds.X != 0.1 ||
		*source.OCR.Blocks[0].Confidence != 0.9 {
		t.Fatalf("snapshot mutation changed internal task: %+v", source.OCR)
	}
}
