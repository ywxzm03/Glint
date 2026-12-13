//go:build darwin

package macos

import (
	"fmt"
	"runtime"
	"structs"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	applicationServicesPath = "/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices"
	appKitPath              = "/System/Library/Frameworks/AppKit.framework/AppKit"
	avFAPath                = "/System/Library/Frameworks/AVFAudio.framework/AVFAudio"
	coreFoundationPath      = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
	coreGraphicsPath        = "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"
	coreImagePath           = "/System/Library/Frameworks/CoreImage.framework/CoreImage"
	coreMediaPath           = "/System/Library/Frameworks/CoreMedia.framework/CoreMedia"
	imageIOPath             = "/System/Library/Frameworks/ImageIO.framework/ImageIO"
	naturalLanguagePath     = "/System/Library/Frameworks/NaturalLanguage.framework/NaturalLanguage"
	screenCaptureKitPath    = "/System/Library/Frameworks/ScreenCaptureKit.framework/ScreenCaptureKit"
	securityPath            = "/System/Library/Frameworks/Security.framework/Security"
	libObjCPath             = "/usr/lib/libobjc.A.dylib"
	libSystemPath           = "/usr/lib/libSystem.B.dylib"
)

type cgPoint struct {
	_    structs.HostLayout
	X, Y float64
}

type cgSize struct {
	_    structs.HostLayout
	W, H float64
}

type cgRect struct {
	_      structs.HostLayout
	Origin cgPoint
	Size   cgSize
}

func (r rect) cg() cgRect {
	return cgRect{
		Origin: cgPoint{X: r.x, Y: r.y},
		Size:   cgSize{W: r.width, H: r.height},
	}
}

type nsOperationSystemVersion struct {
	_                   structs.HostLayout
	Major, Minor, Patch int
}

var (
	darwinOnce sync.Once
	darwinErr  error
	darwinAPI  darwinBindings

	selRetain             = objc.RegisterName("retain")
	selRelease            = objc.RegisterName("release")
	selUTF8String         = objc.RegisterName("UTF8String")
	selCount              = objc.RegisterName("count")
	selObjectAtIndex      = objc.RegisterName("objectAtIndex:")
	selObjectForKey       = objc.RegisterName("objectForKey:")
	selUnsignedIntValue   = objc.RegisterName("unsignedIntValue")
	selIntegerValue       = objc.RegisterName("integerValue")
	selRespondsToSelector = objc.RegisterName("respondsToSelector:")
)

type darwinBindings struct {
	poolPush, poolPop   uintptr
	dispatchQueueCreate func(unsafe.Pointer, uintptr) objc.ID
	dispatchRelease     func(objc.ID)

	cfRelease       func(objc.ID)
	cfGetTypeID     func(objc.ID) uintptr
	cfStringTypeID  func() uintptr
	cfDataCreate    func(objc.ID, uintptr) objc.ID
	cfDataLength    func(objc.ID) int64
	cfDataBytes     func(objc.ID) unsafe.Pointer
	axTrusted       func() bool
	axTrustedPrompt func(objc.ID) bool
	axPromptKey     objc.ID
	axApplication   func(int32) objc.ID
	axSetTimeout    func(objc.ID, float32) int32
	axCopyAttribute func(objc.ID, objc.ID, *objc.ID) int32

	cgPreflightScreen func() bool
	cgRequestScreen   func() bool
	cgEventSource     func(uint32) objc.ID
	cgKeyboardEvent   func(objc.ID, uint16, bool) objc.ID
	cgEventSetFlags   func(objc.ID, uint64)
	cgEventPostToPID  func(int32, objc.ID)
	cgImageWidth      func(objc.ID) uintptr
	cgImageHeight     func(objc.ID) uintptr
	cgImageRetain     func(objc.ID) objc.ID
	cgImageRelease    func(objc.ID)

	imageDestinationCreate func(objc.ID, objc.ID, uintptr, objc.ID) objc.ID
	imageDestinationAdd    func(objc.ID, objc.ID, objc.ID)
	imageDestinationFinish func(objc.ID) bool

	sampleBufferValid       func(objc.ID) bool
	sampleBufferReady       func(objc.ID) bool
	sampleBufferImageBuffer func(objc.ID) objc.ID
	sampleBufferAttachments func(objc.ID, bool) objc.ID

	streamFrameStatus objc.ID
	keychain          keychainBindings
}

type keychainBindings struct {
	add    func(objc.ID, *objc.ID) int32
	copy   func(objc.ID, *objc.ID) int32
	update func(objc.ID, objc.ID) int32
	delete func(objc.ID) int32

	class, genericPassword    objc.ID
	service, account, label   objc.ID
	valueData, returnData     objc.ID
	matchLimit, matchLimitOne objc.ID
	cfTrue                    objc.ID
}

func loadDarwin() error {
	darwinOnce.Do(func() {
		libs := map[string]uintptr{}
		for _, path := range []string{
			applicationServicesPath,
			appKitPath,
			avFAPath,
			coreFoundationPath,
			coreGraphicsPath,
			coreImagePath,
			coreMediaPath,
			imageIOPath,
			naturalLanguagePath,
			screenCaptureKitPath,
			securityPath,
			libObjCPath,
			libSystemPath,
		} {
			handle, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
			if err != nil {
				darwinErr = fmt.Errorf("load %s: %w", path, err)
				return
			}
			libs[path] = handle
		}

		darwinAPI.poolPush, _ = purego.Dlsym(libs[libObjCPath], "objc_autoreleasePoolPush")
		darwinAPI.poolPop, _ = purego.Dlsym(libs[libObjCPath], "objc_autoreleasePoolPop")
		bind(libs[libSystemPath], "dispatch_queue_create", &darwinAPI.dispatchQueueCreate)
		bind(libs[libSystemPath], "dispatch_release", &darwinAPI.dispatchRelease)
		darwinAPI.axPromptKey = symbolObject(libs[applicationServicesPath], "kAXTrustedCheckOptionPrompt")
		darwinAPI.streamFrameStatus = symbolObject(libs[screenCaptureKitPath], "SCStreamFrameInfoStatus")
		keychain := &darwinAPI.keychain
		bind(libs[securityPath], "SecItemAdd", &keychain.add)
		bind(libs[securityPath], "SecItemCopyMatching", &keychain.copy)
		bind(libs[securityPath], "SecItemUpdate", &keychain.update)
		bind(libs[securityPath], "SecItemDelete", &keychain.delete)
		keychain.class = symbolObject(libs[securityPath], "kSecClass")
		keychain.genericPassword = symbolObject(libs[securityPath], "kSecClassGenericPassword")
		keychain.service = symbolObject(libs[securityPath], "kSecAttrService")
		keychain.account = symbolObject(libs[securityPath], "kSecAttrAccount")
		keychain.label = symbolObject(libs[securityPath], "kSecAttrLabel")
		keychain.valueData = symbolObject(libs[securityPath], "kSecValueData")
		keychain.returnData = symbolObject(libs[securityPath], "kSecReturnData")
		keychain.matchLimit = symbolObject(libs[securityPath], "kSecMatchLimit")
		keychain.matchLimitOne = symbolObject(libs[securityPath], "kSecMatchLimitOne")
		keychain.cfTrue = symbolObject(libs[coreFoundationPath], "kCFBooleanTrue")

		bind(libs[coreFoundationPath], "CFRelease", &darwinAPI.cfRelease)
		bind(libs[coreFoundationPath], "CFGetTypeID", &darwinAPI.cfGetTypeID)
		bind(libs[coreFoundationPath], "CFStringGetTypeID", &darwinAPI.cfStringTypeID)
		bind(libs[coreFoundationPath], "CFDataCreateMutable", &darwinAPI.cfDataCreate)
		bind(libs[coreFoundationPath], "CFDataGetLength", &darwinAPI.cfDataLength)
		bind(libs[coreFoundationPath], "CFDataGetBytePtr", &darwinAPI.cfDataBytes)

		bind(libs[applicationServicesPath], "AXIsProcessTrusted", &darwinAPI.axTrusted)
		bind(libs[applicationServicesPath], "AXIsProcessTrustedWithOptions", &darwinAPI.axTrustedPrompt)
		bind(libs[applicationServicesPath], "AXUIElementCreateApplication", &darwinAPI.axApplication)
		bind(libs[applicationServicesPath], "AXUIElementSetMessagingTimeout", &darwinAPI.axSetTimeout)
		bind(libs[applicationServicesPath], "AXUIElementCopyAttributeValue", &darwinAPI.axCopyAttribute)

		bind(libs[coreGraphicsPath], "CGPreflightScreenCaptureAccess", &darwinAPI.cgPreflightScreen)
		bind(libs[coreGraphicsPath], "CGRequestScreenCaptureAccess", &darwinAPI.cgRequestScreen)
		bind(libs[coreGraphicsPath], "CGEventSourceCreate", &darwinAPI.cgEventSource)
		bind(libs[coreGraphicsPath], "CGEventCreateKeyboardEvent", &darwinAPI.cgKeyboardEvent)
		bind(libs[coreGraphicsPath], "CGEventSetFlags", &darwinAPI.cgEventSetFlags)
		bind(libs[coreGraphicsPath], "CGEventPostToPid", &darwinAPI.cgEventPostToPID)
		bind(libs[coreGraphicsPath], "CGImageGetWidth", &darwinAPI.cgImageWidth)
		bind(libs[coreGraphicsPath], "CGImageGetHeight", &darwinAPI.cgImageHeight)
		bind(libs[coreGraphicsPath], "CGImageRetain", &darwinAPI.cgImageRetain)
		bind(libs[coreGraphicsPath], "CGImageRelease", &darwinAPI.cgImageRelease)

		bind(libs[imageIOPath], "CGImageDestinationCreateWithData", &darwinAPI.imageDestinationCreate)
		bind(libs[imageIOPath], "CGImageDestinationAddImage", &darwinAPI.imageDestinationAdd)
		bind(libs[imageIOPath], "CGImageDestinationFinalize", &darwinAPI.imageDestinationFinish)

		bind(libs[coreMediaPath], "CMSampleBufferIsValid", &darwinAPI.sampleBufferValid)
		bind(libs[coreMediaPath], "CMSampleBufferDataIsReady", &darwinAPI.sampleBufferReady)
		bind(libs[coreMediaPath], "CMSampleBufferGetImageBuffer", &darwinAPI.sampleBufferImageBuffer)
		bind(libs[coreMediaPath], "CMSampleBufferGetSampleAttachmentsArray", &darwinAPI.sampleBufferAttachments)
	})
	return darwinErr
}

func bind[T any](lib uintptr, name string, target *T) {
	if darwinErr != nil {
		return
	}
	addr, err := purego.Dlsym(lib, name)
	if err != nil {
		darwinErr = fmt.Errorf("find %s: %w", name, err)
		return
	}
	purego.RegisterFunc(target, addr)
}

func symbolObject(lib uintptr, name string) objc.ID {
	if darwinErr != nil {
		return 0
	}
	addr, err := purego.Dlsym(lib, name)
	if err != nil {
		darwinErr = fmt.Errorf("find %s: %w", name, err)
		return 0
	}
	return **(**objc.ID)(unsafe.Pointer(&addr))
}

func class(name string) objc.ID {
	return objc.ID(objc.GetClass(name))
}

func sel(name string) objc.SEL {
	return objc.RegisterName(name)
}

func send(receiver objc.ID, name string, args ...any) objc.ID {
	return receiver.Send(sel(name), args...)
}

func withPool(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool, _, _ := purego.SyscallN(darwinAPI.poolPush)
	defer purego.SyscallN(darwinAPI.poolPop, pool)
	fn()
}

func nsString(value string) objc.ID {
	cstr := append([]byte(value), 0)
	return send(class("NSString"), "stringWithUTF8String:", &cstr[0])
}

func goString(value objc.ID) string {
	if value == 0 {
		return ""
	}
	p := objc.Send[unsafe.Pointer](value, selUTF8String)
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(p, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(p), n))
}

func release(value objc.ID) {
	if value != 0 {
		value.Send(selRelease)
	}
}

func createDispatchQueue(label string) objc.ID {
	name := append([]byte(label), 0)
	return darwinAPI.dispatchQueueCreate(unsafe.Pointer(&name[0]), 0)
}
