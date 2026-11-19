package darwin

import "github.com/ebitengine/purego/objc"

const (
	layerMinYMargin = 1 << 3
	layerMaxYMargin = 1 << 5
)

var (
	contentViewSelector       = objc.RegisterName("contentView")
	subviewsSelector          = objc.RegisterName("subviews")
	layerSelector             = objc.RegisterName("layer")
	sublayersSelector         = objc.RegisterName("sublayers")
	countSelector             = objc.RegisterName("count")
	objectAtIndexSelector     = objc.RegisterName("objectAtIndex:")
	isKindOfClassSelector     = objc.RegisterName("isKindOfClass:")
	isGeometryFlippedSelector = objc.RegisterName("isGeometryFlipped")
	autoresizingMaskSelector  = objc.RegisterName("autoresizingMask")
	setAutoresizingSelector   = objc.RegisterName("setAutoresizingMask:")
)

func AnchorMetalSurface(window uintptr) {
	if metal := objc.GetClass("CAMetalLayer"); metal != 0 {
		anchorMetalLayers(objc.ID(window).Send(contentViewSelector), metal)
	}
}

func anchorMetalLayers(view objc.ID, metal objc.Class) {
	root := view.Send(layerSelector)
	layers := root.Send(sublayersSelector)
	for index, count := objc.ID(0), layers.Send(countSelector); index < count; index++ {
		layer := layers.Send(objectAtIndexSelector, index)
		if layer.Send(isKindOfClassSelector, metal) == 0 {
			continue
		}
		margin := objc.ID(layerMinYMargin)
		if root.Send(isGeometryFlippedSelector) != 0 {
			margin = layerMaxYMargin
		}
		if layer.Send(autoresizingMaskSelector) != margin {
			layer.Send(setAutoresizingSelector, margin)
		}
	}
	children := view.Send(subviewsSelector)
	for index, count := objc.ID(0), children.Send(countSelector); index < count; index++ {
		anchorMetalLayers(children.Send(objectAtIndexSelector, index), metal)
	}
}
