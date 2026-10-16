//go:build darwin && cgo

#import <Cocoa/Cocoa.h>

@interface BacklogQuotaView : NSView
@property(nonatomic) NSInteger filled;
@property(nonatomic) BOOL weekly;
@property(nonatomic) BOOL available;
@end
@implementation BacklogQuotaView
- (void)drawRect:(NSRect)dirtyRect {
    // Draw all ten cells on the same grid, including empty/unknown cells.
    NSColor *active = self.weekly ? [NSColor systemGreenColor] : [NSColor systemBlueColor];
    for (NSInteger i = 0; i < 10; i++) {
        NSRect cell = NSMakeRect(22 + i * 14, 5, 11, 11);
        [(self.available && i < self.filled ? active : [NSColor systemGrayColor]) setFill];
        NSBezierPath *path = [NSBezierPath bezierPathWithRoundedRect:cell xRadius:2 yRadius:2];
        if (self.available) [path fill];
        else { [[NSColor systemGrayColor] setStroke]; [path setLineWidth:1.2]; [path stroke]; }
    }
}
@end

void backlogInstallQuotaMenu(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        [[NSNotificationCenter defaultCenter] addObserverForName:NSMenuDidBeginTrackingNotification
            object:nil queue:nil usingBlock:^(NSNotification *notification) {
            NSMenu *menu = notification.object;
            for (NSMenuItem *item in menu.itemArray) {
                NSString *title = item.title;
                if (title.length != 11) continue;
                unichar prefix = [title characterAtIndex:0];
                if (prefix != 0x200b && prefix != 0x200c) continue;
                NSInteger filled = 0;
                BOOL valid = YES, available = YES;
                for (NSUInteger i=1; i<title.length; i++) {
                    unichar ch = [title characterAtIndex:i];
                    if (ch == 0x2588) filled++;
                    else if (ch == 0x2592) available = NO;
                    else if (ch != 0x2591) valid = NO;
                }
                if (!valid) continue;
                BacklogQuotaView *view = [[BacklogQuotaView alloc] initWithFrame:NSMakeRect(0,0,184,22)];
                view.filled = filled; view.weekly = prefix == 0x200c; view.available = available;
                [view setAccessibilityLabel:view.weekly ? @"Weekly quota remaining" : @"Five-hour quota remaining"];
                [view setAccessibilityValue:available ? [NSString stringWithFormat:@"Approximately %ld percent", (long)filled*10] : @"Unavailable"];
                item.view = view;
                [view release];
            }
        }];
    });
}
