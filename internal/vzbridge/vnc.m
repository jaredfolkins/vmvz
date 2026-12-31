#import "native.h"
#import "vnc.h"
#import <Foundation/Foundation.h>
#import <Virtualization/Virtualization.h>
#import <dispatch/dispatch.h>
#import <objc/message.h>
#import <objc/runtime.h>

void *vmvz_newVNCServer(void *vmPtr, uint16_t port, const char *passwordUTF8, bool hasPassword)
{
    if (vmPtr == NULL) {
        return NULL;
    }
    Class srvCls = NSClassFromString(@"_VZVNCServer");
    if (srvCls == Nil) {
        return NULL;
    }
    Class secCls = hasPassword
        ? NSClassFromString(@"_VZVNCAuthenticationSecurityConfiguration")
        : NSClassFromString(@"_VZVNCSecurityConfiguration");
    if (secCls == Nil) {
        return NULL;
    }

    dispatch_queue_t q = (dispatch_queue_t)vz_objectQueue(vmPtr);
    if (q == NULL) {
        return NULL;
    }

    __block id serverObj = nil;
    NSString *pw = nil;
    if (hasPassword) {
        if (passwordUTF8 == NULL) {
            return NULL;
        }
        pw = [[NSString alloc] initWithUTF8String:passwordUTF8];
        if (pw == nil) {
            return NULL;
        }
    }

    dispatch_sync(q, ^{
        @autoreleasepool {
            id secAlloc = ((id (*)(id, SEL))objc_msgSend)((id)secCls, sel_registerName("alloc"));
            id sec = nil;
            if (hasPassword) {
                sec = ((id (*)(id, SEL, NSString *))objc_msgSend)(secAlloc, sel_registerName("initWithPassword:"), pw);
            } else {
                sec = ((id (*)(id, SEL))objc_msgSend)(secAlloc, sel_registerName("init"));
            }
            if (sec == nil) {
                return;
            }
            id srvAlloc = ((id (*)(id, SEL))objc_msgSend)((id)srvCls, sel_registerName("alloc"));
            id srv = ((id (*)(id, SEL, uint16_t, dispatch_queue_t, id))objc_msgSend)(
                srvAlloc,
                sel_registerName("initWithPort:queue:securityConfiguration:"),
                port,
                q,
                sec
            );
            [sec release];
            if (srv == nil) {
                return;
            }
            ((void (*)(id, SEL, id))objc_msgSend)(srv, sel_registerName("setVirtualMachine:"), (id)vmPtr);
            ((void (*)(id, SEL))objc_msgSend)(srv, sel_registerName("start"));
            serverObj = srv; // +1 retained from alloc/init
        }
    });

    if (pw != nil) {
        [pw release];
    }
    if (serverObj != nil) {
        vz_setObjectQueue((void *)serverObj, (void *)q);
    }
    return (void *)serverObj;
}

uint16_t vmvz_vncServerPort(void *srvPtr)
{
    if (srvPtr == NULL) {
        return 0;
    }
    dispatch_queue_t q = (dispatch_queue_t)vz_objectQueue(srvPtr);
    if (q == NULL) {
        return 0;
    }
    __block uint16_t port = 0;
    dispatch_sync(q, ^{
        @autoreleasepool {
            port = ((uint16_t (*)(id, SEL))objc_msgSend)((id)srvPtr, sel_registerName("port"));
        }
    });
    return port;
}

void vmvz_stopVNCServer(void *srvPtr)
{
    if (srvPtr == NULL) {
        return;
    }
    dispatch_queue_t q = (dispatch_queue_t)vz_objectQueue(srvPtr);
    if (q == NULL) {
        return;
    }
    dispatch_sync(q, ^{
        @autoreleasepool {
            id srv = (id)srvPtr;
            ((void (*)(id, SEL))objc_msgSend)(srv, sel_registerName("stop"));
            ((void (*)(id, SEL, id))objc_msgSend)(srv, sel_registerName("setVirtualMachine:"), nil);
        }
    });
}
