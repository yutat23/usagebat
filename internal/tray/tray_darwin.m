#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <UserNotifications/UserNotifications.h>

#include "tray_darwin.h"
#include "_cgo_export.h"

@interface UBDelegate : NSObject <NSApplicationDelegate, NSPopoverDelegate, NSWindowDelegate, WKScriptMessageHandler>
@property(strong) NSStatusItem *item;
@property(strong) NSMenu *menu;
@property(strong) NSPopover *popup;
@property(strong) NSPanel *widget;
@end

static UBDelegate *gDelegate = nil;

// Quick view follows its content between these heights. The lower bound keeps
// the forecast panel usable; taller content scrolls.
static const CGFloat kPopupWidth = 404, kPopupMinHeight = 240, kPopupMaxHeight = 605;
// Reopen at the last height so the popover does not visibly shrink each time.
static CGFloat gPopupHeight = kPopupMaxHeight;

@implementation UBDelegate

- (void)applicationDidFinishLaunching:(NSNotification *)note {
  self.item = [[NSStatusBar systemStatusBar]
      statusItemWithLength:NSVariableStatusItemLength];
  self.menu = [[NSMenu alloc] init];
  // Rows are enabled explicitly; AppKit's automatic enabling would grey out
  // every item because they have no responder-chain target.
  [self.menu setAutoenablesItems:NO];
  self.item.button.target = self;
  self.item.button.action = @selector(openTray:);
  [self.item.button sendActionOn:NSEventMaskLeftMouseUp | NSEventMaskRightMouseUp];
  self.item.button.imagePosition = NSImageOnly;

  // The Go side owns all state. Polling from the main thread means every
  // AppKit mutation happens where AppKit requires it, with no cross-thread
  // dispatch and no partially applied updates.
  [NSTimer scheduledTimerWithTimeInterval:0.2
                                   target:self
                                 selector:@selector(tick:)
                                 userInfo:nil
                                  repeats:YES];
  ubReady();
}

- (void)openTray:(NSStatusBarButton *)button {
  NSEvent *event = NSApp.currentEvent;
  if (event.type == NSEventTypeRightMouseUp || (event.modifierFlags & NSEventModifierFlagControl)) {
    [self.popup close];
    [self.menu popUpMenuPositioningItem:nil atLocation:NSMakePoint(0, NSMinY(button.bounds)) inView:button];
  } else if (self.popup.shown) {
    [self.popup close];
  } else {
    ubMenuClicked(0);
  }
}

- (void)popoverDidClose:(NSNotification *)note {
  if (note.object == self.popup) self.popup = nil;
}

- (void)userContentController:(WKUserContentController *)controller
      didReceiveScriptMessage:(WKScriptMessage *)message {
  if (!self.popup || message.webView != self.popup.contentViewController.view ||
      ![message.body isKindOfClass:[NSNumber class]]) return;
  CGFloat height = MAX(kPopupMinHeight, MIN(kPopupMaxHeight, ceil([message.body doubleValue])));
  if (height == self.popup.contentSize.height) return;
  gPopupHeight = height;
  self.popup.contentSize = NSMakeSize(kPopupWidth, height);
}

- (void)windowWillClose:(NSNotification *)note {
  if (note.object == self.widget) self.widget = nil;
}

- (void)tick:(NSTimer *)timer {
  ubTick();
}

- (void)clicked:(NSMenuItem *)sender {
  ubMenuClicked((int)sender.tag);
}

@end

// Keep the two web views isolated from Safari and release them on close.
void ubOpenPanel(const char *url, int widget) {
  NSString *target = [NSString stringWithUTF8String:url];
  dispatch_async(dispatch_get_main_queue(), ^{
    if (widget && gDelegate.widget) {
      [gDelegate.widget orderFrontRegardless];
      return;
    }
    if (!widget && gDelegate.popup.shown) return;
    NSSize size = widget ? NSMakeSize(350, 385) : NSMakeSize(kPopupWidth, gPopupHeight);
    NSRect frame = NSMakeRect(0, 0, size.width, size.height);
    WKWebViewConfiguration *config = [WKWebViewConfiguration new];
    config.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore];
    if (!widget) [config.userContentController addScriptMessageHandler:gDelegate name:@"height"];
    WKWebView *view = [[WKWebView alloc] initWithFrame:frame configuration:config];
    [view loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:target]]];
    if (widget) {
      NSPanel *panel = [[NSPanel alloc] initWithContentRect:frame
          styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskResizable
          backing:NSBackingStoreBuffered defer:NO];
      panel.title = @"usagebat";
      panel.releasedWhenClosed = NO;
      panel.floatingPanel = YES;
      panel.hidesOnDeactivate = NO;
      panel.level = NSFloatingWindowLevel;
      panel.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorFullScreenAuxiliary;
      panel.contentMinSize = NSMakeSize(250, 120);
      panel.contentView = view;
      panel.delegate = gDelegate;
      gDelegate.widget = panel;
      [panel center];
      [panel setFrameAutosaveName:@"usagebat-widget"];
      [panel orderFrontRegardless];
    } else {
      NSViewController *controller = [NSViewController new];
      controller.view = view;
      NSPopover *popup = [NSPopover new];
      popup.contentViewController = controller;
      popup.contentSize = size;
      popup.behavior = NSPopoverBehaviorTransient;
      popup.delegate = gDelegate;
      gDelegate.popup = popup;
      NSStatusBarButton *button = gDelegate.item.button;
      [popup showRelativeToRect:button.bounds ofView:button preferredEdge:NSRectEdgeMinY];
    }
  });
}

void ubRun(void) {
  @autoreleasepool {
    [NSApplication sharedApplication];
    // Accessory: menu-bar presence only, no Dock tile and no main menu.
    [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
    gDelegate = [[UBDelegate alloc] init];
    [NSApp setDelegate:gDelegate];
    [NSApp run];
  }
}

static int ubReadDarkMode(void) {
  NSAppearance *appearance = gDelegate.item.button.effectiveAppearance;
  if (appearance == nil) {
    appearance = NSApp.effectiveAppearance;
  }
  NSString *match = [appearance bestMatchFromAppearancesWithNames:@[
    NSAppearanceNameAqua, NSAppearanceNameDarkAqua
  ]];
  return [match isEqualToString:NSAppearanceNameDarkAqua] ? 1 : 0;
}

int ubIsDarkMode(void) {
  if ([NSThread isMainThread]) {
    return ubReadDarkMode();
  }
  __block int dark = 0;
  dispatch_sync(dispatch_get_main_queue(), ^{
    dark = ubReadDarkMode();
  });
  return dark;
}

void ubSetIcon(const void *bytes, int len, double widthPt, double heightPt) {
  if (gDelegate == nil || bytes == NULL || len <= 0) {
    return;
  }
  @autoreleasepool {
    NSData *data = [NSData dataWithBytes:bytes length:(NSUInteger)len];
    NSImage *image = [[NSImage alloc] initWithData:data];
    if (image == nil) {
      return;
    }
    // The bitmap is rendered at an integer multiple of this logical size, so
    // setting the size here maps art dots onto backing pixels exactly.
    [image setSize:NSMakeSize(widthPt, heightPt)];
    image.template = NO;
    gDelegate.item.button.image = image;
    gDelegate.item.button.imagePosition = NSImageOnly;
  }
}

void ubSetTooltip(const char *s) {
  if (gDelegate == nil || s == NULL) {
    return;
  }
  gDelegate.item.button.toolTip = [NSString stringWithUTF8String:s];
}

static UNNotificationRequest *ubNotificationRequest(NSString *title, NSString *body) {
  UNMutableNotificationContent *content = [[UNMutableNotificationContent alloc] init];
  content.title = title;
  content.body = body;
  content.sound = [UNNotificationSound defaultSound];
  NSString *identifier = [NSString stringWithFormat:@"usagebat-reset-%@", [[NSUUID UUID] UUIDString]];
  return [UNNotificationRequest requestWithIdentifier:identifier content:content trigger:nil];
}

UBNotificationResult ubNotify(const char *title, const char *body) {
  if (title == NULL || body == NULL) return UBNotificationRejected;
  @try {
    NSBundle *bundle = [NSBundle mainBundle];
    if (![bundle.bundleURL.pathExtension.lowercaseString isEqualToString:@"app"] ||
        bundle.bundleIdentifier.length == 0) {
      return UBNotificationInvalidBundle;
    }
    NSString *titleCopy = [NSString stringWithUTF8String:title];
    NSString *bodyCopy = [NSString stringWithUTF8String:body];
    if (titleCopy == nil || bodyCopy == nil) return UBNotificationRejected;

    UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
    dispatch_semaphore_t completed = dispatch_semaphore_create(0);
    __block UBNotificationResult result = UBNotificationRejected;
    void (^finish)(UBNotificationResult) = ^(UBNotificationResult value) {
      result = value;
      dispatch_semaphore_signal(completed);
    };
    [center getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *settings) {
      if (settings.authorizationStatus == UNAuthorizationStatusAuthorized ||
          settings.authorizationStatus == UNAuthorizationStatusProvisional) {
        [center addNotificationRequest:ubNotificationRequest(titleCopy, bodyCopy)
                  withCompletionHandler:^(NSError *error) {
          finish(error == nil ? UBNotificationAccepted : UBNotificationRejected);
        }];
        return;
      }
      if (settings.authorizationStatus == UNAuthorizationStatusNotDetermined) {
        [center requestAuthorizationWithOptions:(UNAuthorizationOptionAlert | UNAuthorizationOptionSound)
                              completionHandler:^(BOOL granted, NSError *error) {}];
        // A user can take arbitrarily long to answer. Leave the event eligible
        // so the next refresh can schedule it once permission has been granted.
        finish(UBNotificationPermissionPending);
        return;
      }
      finish(UBNotificationPermissionDenied);
    }];
    if (dispatch_semaphore_wait(completed, dispatch_time(DISPATCH_TIME_NOW, 5 * NSEC_PER_SEC)) != 0) {
      return UBNotificationTimedOut;
    }
    return result;
  } @catch (NSException *exception) {
    return UBNotificationInvalidBundle;
  }
}

void ubClearMenu(void) {
  if (gDelegate == nil) {
    return;
  }
  [gDelegate.menu removeAllItems];
}

void ubAddItem(const char *title, int tag, int enabled, int checked, int indent,
               int isSeparator) {
  if (gDelegate == nil) {
    return;
  }
  if (isSeparator) {
    [gDelegate.menu addItem:[NSMenuItem separatorItem]];
    return;
  }
  @autoreleasepool {
    NSString *text = title == NULL ? @"" : [NSString stringWithUTF8String:title];
    NSMenuItem *mi = [[NSMenuItem alloc] initWithTitle:text
                                               action:@selector(clicked:)
                                        keyEquivalent:@""];
    mi.target = gDelegate;
    mi.tag = tag;
    mi.enabled = enabled ? YES : NO;
    mi.state = checked ? NSControlStateValueOn : NSControlStateValueOff;
    mi.indentationLevel = indent;
    [gDelegate.menu addItem:mi];
  }
}

void ubQuit(void) {
  dispatch_async(dispatch_get_main_queue(), ^{
    [NSApp terminate:nil];
  });
}
