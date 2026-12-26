package main

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <Security/Security.h>
#include <stdlib.h>

// The app is distributed outside the App Store. Store a generic password
// in the user's local login keychain, scoped to a single Namecheap zone.
static int secret(int op, const char *zone, const void *data, long len, void *out) {
 CFStringRef account = CFStringCreateWithCString(NULL, zone, kCFStringEncodingUTF8);
 if (!account) return -1;
 CFMutableDictionaryRef query = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
 CFDictionarySetValue(query, kSecClass, kSecClassGenericPassword);
 CFDictionarySetValue(query, kSecAttrService, CFSTR("Crusal Namecheap Dynamic DNS"));
 CFDictionarySetValue(query, kSecAttrAccount, account);
 CFRelease(account);
 OSStatus status;
 if (op == 1) {
   CFDataRef value = CFDataCreate(NULL, data, len);
   CFDictionarySetValue(query, kSecValueData, value);
   CFRelease(value);
   status = SecItemAdd(query, NULL);
 } else if (op == 2) {
   status = SecItemDelete(query);
   if (status == errSecItemNotFound) status = errSecSuccess;
 } else {
   CFDictionarySetValue(query, kSecReturnData, kCFBooleanTrue);
   CFTypeRef item = NULL;
   status = SecItemCopyMatching(query, &item);
   if (status == errSecSuccess && item) {
     CFIndex n = CFDataGetLength((CFDataRef)item);
     if (n > 0 && n <= 512) {
       CFDataGetBytes((CFDataRef)item, CFRangeMake(0,n), out);
       status = (int)n;
     } else status = -1;
     CFRelease(item);
   }
 }
 CFRelease(query);
 return status;
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

var errKeychain = errors.New("Cannot access the Namecheap password in Keychain. Unlock your login keychain and try again.")

func keychain(op int, zone, password string) (string, error) {
	account := C.CString(zone)
	defer C.free(unsafe.Pointer(account))
	var data unsafe.Pointer
	if op == 1 {
		if len(password) == 0 || len(password) > 512 {
			return "", errors.New("Enter the domain’s Dynamic DNS password.")
		}
		data = C.CBytes([]byte(password))
		defer C.free(data)
	}
	var buf [512]byte
	n := int(C.secret(C.int(op), account, data, C.long(len(password)), unsafe.Pointer(&buf[0])))
	if op == 0 && n > 0 && n <= len(buf) {
		return string(buf[:n]), nil
	}
	if op != 0 && n == 0 {
		return "", nil
	}
	if n == -25299 {
		return "", errors.New("A password for this domain already exists in Keychain. Remove the previous Crusal Namecheap Dynamic DNS entry before reconnecting.")
	}
	return "", errKeychain
}
