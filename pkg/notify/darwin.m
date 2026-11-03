//go:build darwin && cgo

#import <Cocoa/Cocoa.h>
#import <UserNotifications/UserNotifications.h>

extern void backlogOnNotificationClick(const char *slug, const char *taskID);

@interface BacklogNotificationDelegate : NSObject <UNUserNotificationCenterDelegate>
@end

@implementation BacklogNotificationDelegate

- (void)userNotificationCenter:(UNUserNotificationCenter *)center
       willPresentNotification:(UNNotification *)notification
         withCompletionHandler:(void (^)(UNNotificationPresentationOptions options))completionHandler {
    completionHandler(UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionSound);
}

- (void)userNotificationCenter:(UNUserNotificationCenter *)center
didReceiveNotificationResponse:(UNNotificationResponse *)response
         withCompletionHandler:(void (^)(void))completionHandler {
    NSDictionary *userInfo = response.notification.request.content.userInfo;
    if (userInfo != nil) {
        NSString *slug = userInfo[@"project_slug"];
        NSString *taskID = userInfo[@"task_id"];
        if (slug != nil && taskID != nil) {
            dispatch_async(dispatch_get_main_queue(), ^{
                [NSApp activateIgnoringOtherApps:YES];
            });
            backlogOnNotificationClick([slug UTF8String], [taskID UTF8String]);
        }
    }
    completionHandler();
}

@end

static BacklogNotificationDelegate *gBacklogNotificationDelegate = nil;

static inline bool isBundled(void) {
    return [[NSBundle mainBundle] bundleIdentifier] != nil;
}

void backlogInitNotifications(void) {
    static dispatch_once_t onceToken;
    dispatch_once(&onceToken, ^{
        if (isBundled()) {
            gBacklogNotificationDelegate = [[BacklogNotificationDelegate alloc] init];
            UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
            center.delegate = gBacklogNotificationDelegate;

            [center requestAuthorizationWithOptions:(UNAuthorizationOptionAlert | UNAuthorizationOptionSound | UNAuthorizationOptionBadge)
                                  completionHandler:^(BOOL granted, NSError * _Nullable error) {
                if (error != nil) {
                    NSLog(@"[Backlog] Notification authorization error: %@", error);
                }
            }];
        }
    });
}

bool backlogSendNativeNotification(const char *cTitle, const char *cSubtitle, const char *cBody, const char *cProjectSlug, const char *cTaskID) {
    if (!isBundled()) {
        return false;
    }

    backlogInitNotifications();

    UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
    [center getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings * _Nonnull settings) {
        if (settings.authorizationStatus == UNAuthorizationStatusDenied) {
            NSLog(@"[Backlog] Notifications are not authorized");
            return;
        }

        UNMutableNotificationContent *content = [[UNMutableNotificationContent alloc] init];
        content.title = [NSString stringWithUTF8String:cTitle];
        if (cSubtitle != NULL && strlen(cSubtitle) > 0) {
            content.subtitle = [NSString stringWithUTF8String:cSubtitle];
        }
        content.body = [NSString stringWithUTF8String:cBody];
        content.sound = [UNNotificationSound defaultSound];
        content.userInfo = @{
            @"project_slug": [NSString stringWithUTF8String:cProjectSlug],
            @"task_id": [NSString stringWithUTF8String:cTaskID],
        };

        NSString *identifier = [NSString stringWithFormat:@"backlog-%s-%s", cProjectSlug, cTaskID];
        UNNotificationRequest *request = [UNNotificationRequest requestWithIdentifier:identifier
                                                                              content:content
                                                                              trigger:nil];

        [center addNotificationRequest:request withCompletionHandler:^(NSError * _Nullable error) {
            if (error != nil) {
                NSLog(@"[Backlog] Failed to add notification request: %@", error);
            }
        }];
    }];

    return true;
}
