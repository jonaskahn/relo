//go:build darwin

package internal

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/go-webgpu/goffi/ffi"

	"github.com/gogpu/systray/internal/darwin"
)

// NSVariableStatusItemLength tells NSStatusBar to size the item to fit its content.
const nsVariableStatusItemLength = -1.0

// menuItemCallbackID is the base for menu item command IDs.
// Each menu item gets baseID + index to route action callbacks.
const menuItemCallbackBaseID = 1000

// Selectors used by the darwin tray implementation.
// Registered lazily on first use.
var darwinSels struct {
	once sync.Once

	alloc   darwin.SEL
	init    darwin.SEL
	release darwin.SEL

	sharedApplication       darwin.SEL
	setActivationPolicy     darwin.SEL
	run                     darwin.SEL
	stop                    darwin.SEL
	finishLaunching         darwin.SEL
	setApplicationIconImage darwin.SEL
	nextEventMatchingMask   darwin.SEL
	sendEvent               darwin.SEL

	systemStatusBar   darwin.SEL
	statusItemWithLen darwin.SEL
	removeStatusItem  darwin.SEL

	button              darwin.SEL
	setMenu             darwin.SEL
	popUpStatusItemMenu darwin.SEL

	setImage       darwin.SEL
	setToolTip     darwin.SEL
	setTarget      darwin.SEL
	setAction      darwin.SEL
	sendActionOn   darwin.SEL
	processInfo    darwin.SEL
	setProcessName darwin.SEL
	mainMenu       darwin.SEL
	submenu        darwin.SEL
	itemAtIndex    darwin.SEL
	numberOfItems  darwin.SEL
	action         darwin.SEL
	removeItem     darwin.SEL

	initWithData darwin.SEL
	setSize      darwin.SEL
	setTemplate  darwin.SEL

	initWithTitle               darwin.SEL
	addItem                     darwin.SEL
	separatorItem               darwin.SEL
	setSubmenu                  darwin.SEL
	initWithTitleActionKeyEquiv darwin.SEL
	setState                    darwin.SEL
	setEnabled                  darwin.SEL
	setHidden                   darwin.SEL

	performSelectorOnMainThread darwin.SEL

	distantPast   darwin.SEL
	distantFuture darwin.SEL

	defaultUserNotificationCenter darwin.SEL
	deliverNotification           darwin.SEL

	setTitle           darwin.SEL
	setInformativeText darwin.SEL
}

// Classes used by the darwin tray implementation.
var darwinClasses struct {
	once sync.Once

	NSApplication            darwin.Class
	NSStatusBar              darwin.Class
	NSImage                  darwin.Class
	NSMenu                   darwin.Class
	NSMenuItem               darwin.Class
	NSDate                   darwin.Class
	NSAutoreleasePool        darwin.Class
	NSUserNotificationCenter darwin.Class
	NSUserNotification       darwin.Class
	NSProcessInfo            darwin.Class
}

func initDarwinSels() {
	darwinSels.once.Do(func() {
		darwinSels.alloc = darwin.RegisterSelector("alloc")
		darwinSels.init = darwin.RegisterSelector("init")
		darwinSels.release = darwin.RegisterSelector("release")

		darwinSels.sharedApplication = darwin.RegisterSelector("sharedApplication")
		darwinSels.setActivationPolicy = darwin.RegisterSelector("setActivationPolicy:")
		darwinSels.run = darwin.RegisterSelector("run")
		darwinSels.stop = darwin.RegisterSelector("stop:")
		darwinSels.finishLaunching = darwin.RegisterSelector("finishLaunching")
		darwinSels.setApplicationIconImage = darwin.RegisterSelector("setApplicationIconImage:")
		darwinSels.nextEventMatchingMask = darwin.RegisterSelector(
			"nextEventMatchingMask:untilDate:inMode:dequeue:")
		darwinSels.sendEvent = darwin.RegisterSelector("sendEvent:")

		darwinSels.systemStatusBar = darwin.RegisterSelector("systemStatusBar")
		darwinSels.statusItemWithLen = darwin.RegisterSelector("statusItemWithLength:")
		darwinSels.removeStatusItem = darwin.RegisterSelector("removeStatusItem:")

		darwinSels.button = darwin.RegisterSelector("button")
		darwinSels.setMenu = darwin.RegisterSelector("setMenu:")
		darwinSels.popUpStatusItemMenu = darwin.RegisterSelector("popUpStatusItemMenu:")

		darwinSels.setImage = darwin.RegisterSelector("setImage:")
		darwinSels.setToolTip = darwin.RegisterSelector("setToolTip:")
		darwinSels.setTarget = darwin.RegisterSelector("setTarget:")
		darwinSels.setAction = darwin.RegisterSelector("setAction:")
		darwinSels.sendActionOn = darwin.RegisterSelector("sendActionOn:")
		darwinSels.processInfo = darwin.RegisterSelector("processInfo")
		darwinSels.setProcessName = darwin.RegisterSelector("setProcessName:")
		darwinSels.mainMenu = darwin.RegisterSelector("mainMenu")
		darwinSels.submenu = darwin.RegisterSelector("submenu")
		darwinSels.itemAtIndex = darwin.RegisterSelector("itemAtIndex:")
		darwinSels.numberOfItems = darwin.RegisterSelector("numberOfItems")
		darwinSels.action = darwin.RegisterSelector("action")
		darwinSels.removeItem = darwin.RegisterSelector("removeItem:")

		darwinSels.initWithData = darwin.RegisterSelector("initWithData:")
		darwinSels.setSize = darwin.RegisterSelector("setSize:")
		darwinSels.setTemplate = darwin.RegisterSelector("setTemplate:")

		darwinSels.initWithTitle = darwin.RegisterSelector("initWithTitle:")
		darwinSels.addItem = darwin.RegisterSelector("addItem:")
		darwinSels.separatorItem = darwin.RegisterSelector("separatorItem")
		darwinSels.setSubmenu = darwin.RegisterSelector("setSubmenu:")
		darwinSels.initWithTitleActionKeyEquiv = darwin.RegisterSelector(
			"initWithTitle:action:keyEquivalent:")
		darwinSels.setState = darwin.RegisterSelector("setState:")
		darwinSels.setEnabled = darwin.RegisterSelector("setEnabled:")
		darwinSels.setHidden = darwin.RegisterSelector("setHidden:")
		darwinSels.performSelectorOnMainThread = darwin.RegisterSelector(
			"performSelectorOnMainThread:withObject:waitUntilDone:")

		darwinSels.distantPast = darwin.RegisterSelector("distantPast")
		darwinSels.distantFuture = darwin.RegisterSelector("distantFuture")

		darwinSels.defaultUserNotificationCenter = darwin.RegisterSelector(
			"defaultUserNotificationCenter")
		darwinSels.deliverNotification = darwin.RegisterSelector("deliverNotification:")

		darwinSels.setTitle = darwin.RegisterSelector("setTitle:")
		darwinSels.setInformativeText = darwin.RegisterSelector("setInformativeText:")
	})
}

func initDarwinClasses() {
	darwinClasses.once.Do(func() {
		darwinClasses.NSApplication = darwin.GetClass("NSApplication")
		darwinClasses.NSStatusBar = darwin.GetClass("NSStatusBar")
		darwinClasses.NSImage = darwin.GetClass("NSImage")
		darwinClasses.NSMenu = darwin.GetClass("NSMenu")
		darwinClasses.NSMenuItem = darwin.GetClass("NSMenuItem")
		darwinClasses.NSDate = darwin.GetClass("NSDate")
		darwinClasses.NSAutoreleasePool = darwin.GetClass("NSAutoreleasePool")
		darwinClasses.NSUserNotificationCenter = darwin.GetClass("NSUserNotificationCenter")
		darwinClasses.NSUserNotification = darwin.GetClass("NSUserNotification")
		darwinClasses.NSProcessInfo = darwin.GetClass("NSProcessInfo")
	})
}

// darwinTray implements PlatformTray using NSStatusBar/NSStatusItem.
type darwinTray struct {
	statusBar  darwin.ID
	statusItem darwin.ID
	btn        darwin.ID
	nsMenu     darwin.ID
	target     darwin.ID

	callbacks *Callbacks
	iconData  []byte

	// menuActions maps menu item indices to their callbacks.
	// Populated when SetMenu builds the NSMenu hierarchy.
	menuActions    map[int]func()
	nsItems        map[uint32]darwin.ID
	menuMu         sync.Mutex
	pendingUpdates map[uint32]menuItemSnapshot
	destroying     bool
	destroyed      bool
}

// goSystrayTargetClass is the custom ObjC class registered once for click handling.
var (
	goSystrayTargetClass     darwin.Class
	goSystrayButtonClass     darwin.Class
	goSystrayTargetClassOnce sync.Once
	errGoSystrayTargetClass  error
)

// trayRegistry maps GoSystrayTarget ObjC instance pointer to the owning darwinTray.
// In ObjC callbacks, the `self` parameter identifies which target fired,
// allowing correct routing when multiple trays exist.
var (
	trayRegistryMu  sync.RWMutex
	trayRegistryMap = make(map[uintptr]*darwinTray)
	buttonRegistry  = make(map[uintptr]*darwinTray)
	runningNSApp    darwin.ID
)

// NewPlatformTray creates a macOS system tray implementation.
func NewPlatformTray(callbacks *Callbacks) PlatformTray {
	return &darwinTray{
		callbacks:      callbacks,
		menuActions:    make(map[int]func()),
		nsItems:        make(map[uint32]darwin.ID),
		pendingUpdates: make(map[uint32]menuItemSnapshot),
	}
}

// ensureNSApplicationLaunched initializes the shared NSApplication and
// finishes launching it before any NSStatusItem is created. Creating a
// status item before the app launch completes crashes with a
// "CGSConnectionByID" assertion (known macOS pattern: status items must not
// be created before applicationDidFinishLaunching). All steps are idempotent,
// safe to call from Create() and Run().
func ensureNSApplicationLaunched() {
	initDarwinSels()
	initDarwinClasses()

	nsApp := darwinClasses.NSApplication.Send(darwinSels.sharedApplication)
	if nsApp.IsNil() {
		return
	}

	nsApp.Send(darwinSels.finishLaunching)
}

// Create initializes the NSStatusBar item and sets up click handling.
func (t *darwinTray) Create() error {
	ensureNSApplicationLaunched()

	t.statusBar = darwinClasses.NSStatusBar.Send(darwinSels.systemStatusBar)
	if t.statusBar.IsNil() {
		return errors.New("darwin: failed to get NSStatusBar")
	}

	t.statusItem = t.statusBar.SendDouble(darwinSels.statusItemWithLen, nsVariableStatusItemLength)
	if t.statusItem.IsNil() {
		return errors.New("darwin: failed to create NSStatusItem")
	}

	t.btn = t.statusItem.Send(darwinSels.button)
	if t.btn.IsNil() {
		return errors.New("darwin: NSStatusItem has no button")
	}

	targetClass, err := registerGoSystrayTarget()
	if err != nil {
		return fmt.Errorf("darwin: register target class: %w", err)
	}

	t.target = darwin.ID(targetClass).Send(darwinSels.alloc)
	t.target = t.target.Send(darwinSels.init)
	if t.target.IsNil() {
		return errors.New("darwin: failed to create GoSystrayTarget")
	}
	if darwin.SetObjectClass(t.btn, goSystrayButtonClass) == 0 {
		return errors.New("darwin: failed to install status button click handler")
	}

	trayRegistryMu.Lock()
	trayRegistryMap[t.target.Ptr()] = t
	buttonRegistry[t.btn.Ptr()] = t
	trayRegistryMu.Unlock()

	t.btn.SendPtr(darwinSels.setTarget, t.target.Ptr())
	trayClickedSel := darwin.RegisterSelector("trayClicked:")
	t.btn.SendPtr(darwinSels.setAction, uintptr(trayClickedSel))
	t.btn.SendInt(darwinSels.sendActionOn, 1<<2)

	return nil
}

// registerGoSystrayTarget creates a custom ObjC class "GoSystrayTarget" that
// handles button click actions. The class is created once and reused.
func registerGoSystrayTarget() (darwin.Class, error) {
	goSystrayTargetClassOnce.Do(func() {
		nsObjectClass := darwin.GetClass("NSObject")
		if nsObjectClass == 0 {
			errGoSystrayTargetClass = darwin.ErrClassNotFound
			return
		}

		cls := darwin.AllocateClassPair(nsObjectClass, "GoSystrayTarget")
		if cls == 0 {
			errGoSystrayTargetClass = errors.New("darwin: failed to allocate GoSystrayTarget class")
			return
		}

		trayClickedIMP := ffi.NewCallback(func(self, sel, sender uintptr) uintptr {
			trayRegistryMu.RLock()
			t := trayRegistryMap[self]
			trayRegistryMu.RUnlock()
			if t != nil && t.callbacks != nil {
				if fn := t.callbacks.OnClick; fn != nil {
					fn()
				}
			}
			return 0
		})
		darwin.ClassAddMethod(cls, darwin.RegisterSelector("trayClicked:"), trayClickedIMP, "v@:@")

		menuClickedIMP := ffi.NewCallback(func(self, sel, sender uintptr) uintptr {
			trayRegistryMu.RLock()
			t := trayRegistryMap[self]
			trayRegistryMu.RUnlock()
			if t == nil {
				return 0
			}
			tagSel := darwin.RegisterSelector("tag")
			tag := darwin.ID(sender).Send(tagSel)
			idx := int(tag)

			t.menuMu.Lock()
			fn := t.menuActions[idx]
			t.menuMu.Unlock()

			if fn != nil {
				go fn()
			}
			return 0
		})
		darwin.ClassAddMethod(cls, darwin.RegisterSelector("menuItemClicked:"), menuClickedIMP, "v@:@")

		drainUpdatesIMP := ffi.NewCallback(func(self, sel, sender uintptr) uintptr {
			trayRegistryMu.RLock()
			t := trayRegistryMap[self]
			trayRegistryMu.RUnlock()
			if t != nil {
				t.applyPendingUpdates()
			}
			return 0
		})
		darwin.ClassAddMethod(cls, darwin.RegisterSelector("drainUpdates:"), drainUpdatesIMP, "v@:@")

		rightMouseDownIMP := ffi.NewCallback(func(self, sel, event uintptr) uintptr {
			trayRegistryMu.RLock()
			t := buttonRegistry[self]
			trayRegistryMu.RUnlock()
			if t != nil {
				if t.callbacks != nil {
					if fn := t.callbacks.OnRightClick; fn != nil {
						fn()
					}
				}
				_ = t.ShowMenu()
			}
			return 0
		})
		statusButtonClass := darwin.GetClass("NSStatusBarButton")
		if statusButtonClass == 0 {
			errGoSystrayTargetClass = darwin.ErrClassNotFound
			return
		}
		buttonClass := darwin.AllocateClassPair(statusButtonClass, "GoSystrayStatusBarButton")
		if buttonClass == 0 {
			errGoSystrayTargetClass = errors.New("darwin: failed to allocate status button class")
			return
		}
		if !darwin.ClassAddMethod(
			buttonClass,
			darwin.RegisterSelector("rightMouseDown:"),
			rightMouseDownIMP,
			"v@:@",
		) {
			errGoSystrayTargetClass = errors.New("darwin: failed to add right-click handler")
			return
		}
		darwin.RegisterClassPair(buttonClass)
		goSystrayButtonClass = buttonClass

		darwin.RegisterClassPair(cls)
		goSystrayTargetClass = cls
	})

	return goSystrayTargetClass, errGoSystrayTargetClass
}

// SetIcon sets the tray icon from PNG bytes.
// The image is resized to 22x22 points, the standard macOS menu bar icon size.
func (t *darwinTray) SetIcon(png []byte) error {
	if t.statusItem.IsNil() || t.btn.IsNil() {
		return errors.New("darwin: tray not created")
	}

	t.iconData = png

	nsImage := createNSImage(png, false)
	if nsImage.IsNil() {
		return errors.New("darwin: failed to create NSImage from PNG data")
	}

	t.btn.SendPtr(darwinSels.setImage, nsImage.Ptr())

	return nil
}

func (t *darwinTray) SetDockIcon(png []byte) error {
	image := createNSImage(png, false)
	if image.IsNil() {
		return errors.New("darwin: failed to create Dock icon")
	}
	app := darwinClasses.NSApplication.Send(darwinSels.sharedApplication)
	app.SendPtr(darwinSels.setApplicationIconImage, image.Ptr())
	return nil
}

// SetTemplateIcon sets a macOS template image. Template images are monochrome
// and the system automatically adjusts their appearance for the current menu
// bar style (light/dark).
func (t *darwinTray) SetTemplateIcon(png []byte) error {
	if t.statusItem.IsNil() || t.btn.IsNil() {
		return errors.New("darwin: tray not created")
	}

	t.iconData = png

	nsImage := createNSImage(png, true)
	if nsImage.IsNil() {
		return errors.New("darwin: failed to create template NSImage")
	}

	t.btn.SendPtr(darwinSels.setImage, nsImage.Ptr())

	return nil
}

// createNSImage creates an NSImage from PNG data, optionally marking it as
// a template image. The image is resized to 22x22 points.
func createNSImage(png []byte, template bool) darwin.ID {
	initDarwinSels()
	initDarwinClasses()

	nsData := darwin.NewNSData(png)
	if nsData.IsNil() {
		return 0
	}

	nsImage := darwinClasses.NSImage.Send(darwinSels.alloc)
	if nsImage.IsNil() {
		return 0
	}
	nsImage = nsImage.SendPtr(darwinSels.initWithData, nsData.Ptr())
	if nsImage.IsNil() {
		return 0
	}

	nsImage.SendSize(darwinSels.setSize, darwin.NSSize{Width: 22, Height: 22})

	if template {
		nsImage.SendBool(darwinSels.setTemplate, true)
	}

	return nsImage
}

// SetTooltip sets the hover tooltip text.
func (t *darwinTray) SetTooltip(text string) error {
	if t.btn.IsNil() {
		return errors.New("darwin: tray not created")
	}

	nsStr := darwin.NewNSString(text)
	if nsStr.IsNil() {
		return errors.New("darwin: failed to create NSString for tooltip")
	}

	t.btn.SendPtr(darwinSels.setToolTip, nsStr.Ptr())

	return nil
}

func (t *darwinTray) SetAppName(name string) {
	process := darwinClasses.NSProcessInfo.Send(darwinSels.processInfo)
	value := darwin.NewNSString(name)
	if !process.IsNil() && !value.IsNil() {
		process.SendPtr(darwinSels.setProcessName, value.Ptr())
	}
}

func (t *darwinTray) RemoveAppMenuRoles(roles ...string) {
	app := darwinClasses.NSApplication.Send(darwinSels.sharedApplication)
	main := app.Send(darwinSels.mainMenu)
	if main.IsNil() {
		return
	}
	root := main.SendInt(darwinSels.itemAtIndex, 0)
	menu := root.Send(darwinSels.submenu)
	if menu.IsNil() {
		return
	}
	remove := make(map[darwin.SEL]struct{}, len(roles))
	for _, role := range roles {
		remove[darwin.RegisterSelector(role)] = struct{}{}
	}
	for index := int(menu.Send(darwinSels.numberOfItems)) - 1; index >= 0; index-- {
		item := menu.SendInt(darwinSels.itemAtIndex, int64(index))
		action := darwin.SEL(item.Send(darwinSels.action).Ptr())
		if _, ok := remove[action]; ok {
			menu.SendPtr(darwinSels.removeItem, item.Ptr())
		}
	}
}

// SetMenu builds an NSMenu from our Menu struct and attaches it to the status item.
func (t *darwinTray) SetMenu(menu *Menu) error {
	if t.statusItem.IsNil() {
		return errors.New("darwin: tray not created")
	}

	if menu == nil {
		t.statusItem.SendPtr(darwinSels.setMenu, 0)
		t.nsMenu = 0
		return nil
	}

	t.menuMu.Lock()
	t.menuActions = make(map[int]func())
	t.nsItems = make(map[uint32]darwin.ID)
	t.menuMu.Unlock()

	counter := menuItemCallbackBaseID
	nsMenu := t.buildNSMenu("", menu, &counter)
	if nsMenu.IsNil() {
		return errors.New("darwin: failed to build NSMenu")
	}

	t.nsMenu = nsMenu

	return nil
}

func (t *darwinTray) ShowMenu() error {
	if t.statusItem.IsNil() || t.nsMenu.IsNil() {
		return nil
	}
	timer := darwin.NewTimer(0.02, t.target, darwin.RegisterSelector("drainUpdates:"))
	runLoop := darwin.ID(darwin.GetClass("NSRunLoop")).Send(darwin.RegisterSelector("currentRunLoop"))
	common := darwin.NewNSString("kCFRunLoopCommonModes")
	if !common.IsNil() {
		darwin.MsgSendPtrPtr(runLoop, darwin.RegisterSelector("addTimer:forMode:"), timer.Ptr(), common.Ptr())
		common.Send(darwinSels.release)
	}
	defer timer.Send(darwin.RegisterSelector("invalidate"))
	t.statusItem.SendPtr(darwinSels.popUpStatusItemMenu, t.nsMenu.Ptr())
	return nil
}

// buildNSMenu recursively converts a Menu into an NSMenu.
// counter is incremented per item and used as the tag for callback routing.
func (t *darwinTray) buildNSMenu(title string, menu *Menu, counter *int) darwin.ID {
	initDarwinSels()
	initDarwinClasses()

	nsMenu := darwinClasses.NSMenu.Send(darwinSels.alloc)
	if nsMenu.IsNil() {
		return 0
	}

	if title != "" {
		nsTitle := darwin.NewNSString(title)
		nsMenu = nsMenu.SendPtr(darwinSels.initWithTitle, nsTitle.Ptr())
	} else {
		nsMenu = nsMenu.Send(darwinSels.init)
	}
	if nsMenu.IsNil() {
		return 0
	}

	nsMenu.SendBool(darwin.RegisterSelector("setAutoenablesItems:"), false)
	menuClickedSel := darwin.RegisterSelector("menuItemClicked:")

	for _, item := range menu.Items {
		snapshot := item.snapshot()
		switch snapshot.itemType {
		case MenuItemSeparator:
			sep := darwinClasses.NSMenuItem.Send(darwinSels.separatorItem)
			if !sep.IsNil() {
				sep.SendBool(darwinSels.setHidden, snapshot.hidden)
				nsMenu.SendPtr(darwinSels.addItem, sep.Ptr())
			}

		case MenuItemSubmenu:
			nsLabel := darwin.NewNSString(snapshot.label)
			emptyKey := darwin.NewNSString("")
			nsItem := darwinClasses.NSMenuItem.Send(darwinSels.alloc)
			nsItem = darwin.MsgSend3Ptr(nsItem, darwinSels.initWithTitleActionKeyEquiv,
				nsLabel.Ptr(), 0, emptyKey.Ptr())
			if nsItem.IsNil() {
				continue
			}
			nsItem.SendBool(darwinSels.setHidden, snapshot.hidden)

			subMenu := t.buildNSMenu(snapshot.label, item.Submenu, counter)
			if !subMenu.IsNil() {
				nsItem.SendPtr(darwinSels.setSubmenu, subMenu.Ptr())
			}

			nsMenu.SendPtr(darwinSels.addItem, nsItem.Ptr())

			t.menuMu.Lock()
			t.nsItems[snapshot.id] = nsItem
			t.menuMu.Unlock()

		default:
			idx := *counter
			*counter++

			nsLabel := darwin.NewNSString(snapshot.label)
			emptyKey := darwin.NewNSString("")
			nsItem := darwinClasses.NSMenuItem.Send(darwinSels.alloc)

			nsItem = darwin.MsgSend3Ptr(nsItem, darwinSels.initWithTitleActionKeyEquiv,
				nsLabel.Ptr(), uintptr(menuClickedSel), emptyKey.Ptr())
			if nsItem.IsNil() {
				continue
			}
			nsItem.SendBool(darwinSels.setHidden, snapshot.hidden)

			nsItem.SendPtr(darwinSels.setTarget, t.target.Ptr())

			setTagSel := darwin.RegisterSelector("setTag:")
			nsItem.SendInt(setTagSel, int64(idx))

			if snapshot.itemType == MenuItemCheckbox && snapshot.checked {
				nsItem.SendInt(darwinSels.setState, 1)
			}

			if len(snapshot.icon) > 0 {
				nsImage := createNSImage(snapshot.icon, false)
				if !nsImage.IsNil() {
					nsItem.SendPtr(darwinSels.setImage, nsImage.Ptr())
				}
			}

			t.menuMu.Lock()
			if item.OnClick != nil {
				t.menuActions[idx] = item.OnClick
			}
			t.nsItems[snapshot.id] = nsItem
			t.menuMu.Unlock()

			nsMenu.SendPtr(darwinSels.addItem, nsItem.Ptr())
		}
	}

	return nsMenu
}

// UpdateItem dispatches a menu item update to the main thread.
// AppKit requires all UI mutations on the main thread. We enqueue the snapshot
// and call performSelectorOnMainThread to drain the queue safely.
func (t *darwinTray) UpdateItem(item *MenuItem) error {
	return t.updateItem(item.snapshot())
}

func (t *darwinTray) updateItem(item menuItemSnapshot) error {
	t.menuMu.Lock()
	defer t.menuMu.Unlock()
	if t.destroying || t.destroyed || t.target.IsNil() {
		return nil
	}
	if _, ok := t.nsItems[item.id]; !ok {
		return nil
	}
	t.pendingUpdates[item.id] = item
	t.dispatchPendingUpdates()
	return nil
}

func (t *darwinTray) dispatchPendingUpdates() {
	common := darwin.NewNSString("kCFRunLoopCommonModes")
	if common.IsNil() {
		darwin.MsgSend3Ptr(t.target, darwinSels.performSelectorOnMainThread,
			uintptr(darwin.RegisterSelector("drainUpdates:")), 0, 0)
		t.postWakeEvent()
		return
	}
	defer common.Send(darwinSels.release)
	modes := darwin.ID(darwin.GetClass("NSArray")).SendPtr(darwin.RegisterSelector("arrayWithObject:"), common.Ptr())
	if !modes.IsNil() {
		darwin.MsgSend4Ptr(t.target, darwin.RegisterSelector("performSelectorOnMainThread:withObject:waitUntilDone:modes:"),
			uintptr(darwin.RegisterSelector("drainUpdates:")), 0, 0, modes.Ptr())
	} else {
		darwin.MsgSend3Ptr(t.target, darwinSels.performSelectorOnMainThread,
			uintptr(darwin.RegisterSelector("drainUpdates:")), 0, 0)
	}
	t.postWakeEvent()
}

// postWakeEvent nudges the application event loop so a queued drain runs
// even when no user interaction is pending.
func (t *darwinTray) postWakeEvent() {
	trayRegistryMu.RLock()
	nsApp := runningNSApp
	trayRegistryMu.RUnlock()
	darwin.PostAppDefinedEvent(nsApp)
}

func (t *darwinTray) applyPendingUpdates() {
	t.menuMu.Lock()
	if t.destroyed {
		t.menuMu.Unlock()
		return
	}
	if t.destroying {
		t.destroyed = true
		t.pendingUpdates = nil
		t.menuMu.Unlock()
		t.destroyOnMainThread()
		return
	}
	updates := t.pendingUpdates
	t.pendingUpdates = make(map[uint32]menuItemSnapshot)
	t.menuMu.Unlock()
	for _, item := range updates {
		t.applyItemUpdate(item)
	}
}

// applyItemUpdate applies a single snapshot to its NSMenuItem.
// MUST be called on the main thread.
func (t *darwinTray) applyItemUpdate(item menuItemSnapshot) {
	t.menuMu.Lock()
	nsItem, ok := t.nsItems[item.id]
	t.menuMu.Unlock()
	if !ok || nsItem.IsNil() {
		return
	}

	nsTitle := darwin.NewNSString(item.label)
	if !nsTitle.IsNil() {
		nsItem.SendPtr(darwinSels.setTitle, nsTitle.Ptr())
	}

	if item.itemType == MenuItemCheckbox {
		state := int64(0)
		if item.checked {
			state = 1
		}
		nsItem.SendInt(darwinSels.setState, state)
	}

	nsItem.SendBool(darwinSels.setEnabled, !item.disabled)
	nsItem.SendBool(darwinSels.setHidden, item.hidden)

	if len(item.icon) > 0 {
		nsImage := createNSImage(item.icon, true)
		if !nsImage.IsNil() {
			nsImage.SendSize(darwinSels.setSize, darwin.NSSize{Width: 16, Height: 16})
			nsItem.SendPtr(darwinSels.setImage, nsImage.Ptr())
			nsImage.Send(darwinSels.release)
		}
	}
}

// ShowNotification displays an OS-level notification using NSUserNotification.
// NSUserNotification was deprecated in macOS 10.14 in favor of UNUserNotification,
// but remains functional through at least macOS 14. A future version may migrate
// to UNUserNotificationCenter.
func (t *darwinTray) ShowNotification(title, message string) error {
	initDarwinSels()
	initDarwinClasses()

	notification := darwinClasses.NSUserNotification.Send(darwinSels.alloc)
	notification = notification.Send(darwinSels.init)
	if notification.IsNil() {
		return errors.New("darwin: failed to create NSUserNotification")
	}

	nsTitle := darwin.NewNSString(title)
	if !nsTitle.IsNil() {
		notification.SendPtr(darwinSels.setTitle, nsTitle.Ptr())
	}

	nsMessage := darwin.NewNSString(message)
	if !nsMessage.IsNil() {
		notification.SendPtr(darwinSels.setInformativeText, nsMessage.Ptr())
	}

	center := darwinClasses.NSUserNotificationCenter.Send(darwinSels.defaultUserNotificationCenter)
	if center.IsNil() {
		return errors.New("darwin: failed to get NSUserNotificationCenter")
	}

	center.SendPtr(darwinSels.deliverNotification, notification.Ptr())

	return nil
}

// Show makes the tray icon visible. The status item is visible immediately
// after Create(), so this is effectively a no-op unless Hide() was called.
func (t *darwinTray) Show() error {
	if !t.statusItem.IsNil() {
		return nil
	}

	if t.statusBar.IsNil() {
		return errors.New("darwin: tray not created")
	}

	t.statusItem = t.statusBar.SendDouble(darwinSels.statusItemWithLen, nsVariableStatusItemLength)
	if t.statusItem.IsNil() {
		return errors.New("darwin: failed to re-create NSStatusItem")
	}

	t.btn = t.statusItem.Send(darwinSels.button)

	if len(t.iconData) > 0 {
		if err := t.SetIcon(t.iconData); err != nil {
			slog.Warn("darwin: failed to restore icon after Show", "err", err)
		}
	}

	if !t.nsMenu.IsNil() {
		t.statusItem.SendPtr(darwinSels.setMenu, t.nsMenu.Ptr())
	}

	if !t.target.IsNil() && !t.btn.IsNil() {
		t.btn.SendPtr(darwinSels.setTarget, t.target.Ptr())
		trayClickedSel := darwin.RegisterSelector("trayClicked:")
		t.btn.SendPtr(darwinSels.setAction, uintptr(trayClickedSel))
	}

	return nil
}

// Hide removes the status item from the menu bar without destroying the tray.
// Call Show() to make it visible again.
func (t *darwinTray) Hide() error {
	if t.statusBar.IsNil() || t.statusItem.IsNil() {
		return nil
	}

	t.statusBar.SendPtr(darwinSels.removeStatusItem, t.statusItem.Ptr())
	t.statusItem = 0
	t.btn = 0

	return nil
}

// Bounds returns the tray icon's screen position.
// On macOS, NSStatusItem does not provide a direct API for this.
// Returns zeros; callers should not depend on this for positioning.
func (t *darwinTray) Bounds() (int, int, int, int) {
	return 0, 0, 0, 0
}

// Run pumps Cocoa events and pending tray changes on the calling main thread.
// It returns after the last tray's Destroy() has run.
// Only call Run() once per process: the shared NSApplication event loop serves
// all tray icons.
func (t *darwinTray) Run() error {
	initDarwinSels()
	initDarwinClasses()

	nsApp := darwinClasses.NSApplication.Send(darwinSels.sharedApplication)
	if nsApp.IsNil() {
		return errors.New("darwin: failed to get NSApplication")
	}
	trayRegistryMu.Lock()
	runningNSApp = nsApp
	trayRegistryMu.Unlock()

	nsApp.Send(darwinSels.finishLaunching)

	mode := darwin.NewNSString("kCFRunLoopDefaultMode")
	if mode.IsNil() {
		trayRegistryMu.Lock()
		if runningNSApp == nsApp {
			runningNSApp = 0
		}
		trayRegistryMu.Unlock()
		return errors.New("darwin: failed to create the run loop mode")
	}
	defer mode.Send(darwinSels.release)
	for drainDarwinTrays() {
		pool := darwinClasses.NSAutoreleasePool.Send(darwinSels.alloc).Send(darwinSels.init)
		event := darwin.MsgSend4Ptr(nsApp, darwinSels.nextEventMatchingMask, ^uintptr(0), darwinClasses.NSDate.Send(darwinSels.distantFuture).Ptr(), mode.Ptr(), 1)
		remaining := drainDarwinTrays()
		if remaining && !event.IsNil() {
			nsApp.SendPtr(darwinSels.sendEvent, event.Ptr())
		}
		pool.Send(darwin.RegisterSelector("drain"))
		if !remaining {
			break
		}
	}

	trayRegistryMu.Lock()
	if runningNSApp == nsApp {
		runningNSApp = 0
	}
	trayRegistryMu.Unlock()

	return nil
}

// Destroy queues main-thread removal without waiting on a menu or update queue.
// Removing the final tray wakes the event pump so Run returns without another click.
func (t *darwinTray) Destroy() {
	t.menuMu.Lock()
	defer t.menuMu.Unlock()
	if t.target.IsNil() || t.destroying || t.destroyed {
		return
	}
	t.destroying = true
	t.dispatchPendingUpdates()
}

// destroyOnMainThread performs the actual AppKit cleanup.
// MUST be called on the main thread.
func (t *darwinTray) destroyOnMainThread() {
	if !t.nsMenu.IsNil() {
		t.nsMenu.Send(darwin.RegisterSelector("cancelTracking"))
	}
	if !t.statusBar.IsNil() && !t.statusItem.IsNil() {
		t.statusBar.SendPtr(darwinSels.removeStatusItem, t.statusItem.Ptr())
	}

	lastTray := false
	var nsApp darwin.ID
	if !t.target.IsNil() {
		trayRegistryMu.Lock()
		delete(trayRegistryMap, t.target.Ptr())
		delete(buttonRegistry, t.btn.Ptr())
		lastTray = shouldStopDarwinApplication(len(trayRegistryMap))
		nsApp = runningNSApp
		trayRegistryMu.Unlock()
	}

	t.menuMu.Lock()
	defer t.menuMu.Unlock()
	if !t.target.IsNil() {
		t.target.Send(darwinSels.release)
		t.target = 0
	}

	t.statusItem = 0
	t.btn = 0
	t.nsMenu = 0

	if lastTray && !nsApp.IsNil() {
		darwin.PostAppDefinedEvent(nsApp)
	}
}

func shouldStopDarwinApplication(remainingTrays int) bool {
	return remainingTrays == 0
}

func drainDarwinTrays() bool {
	trayRegistryMu.RLock()
	trays := make([]*darwinTray, 0, len(trayRegistryMap))
	for _, tray := range trayRegistryMap {
		trays = append(trays, tray)
	}
	trayRegistryMu.RUnlock()
	for _, tray := range trays {
		tray.applyPendingUpdates()
	}
	trayRegistryMu.RLock()
	defer trayRegistryMu.RUnlock()
	return len(trayRegistryMap) > 0
}
