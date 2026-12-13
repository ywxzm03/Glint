//go:build darwin

package macos

import (
	"context"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

const (
	keychainSuccess      int32 = 0
	keychainItemNotFound int32 = -25300
	keychainDuplicate    int32 = -25299
)

func (*nativeMacOS) ReadCredential(
	ctx context.Context,
	service string,
	account string,
) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var (
		data   []byte
		failed bool
	)
	withPool(func() {
		query := keychainQuery(service, account)
		send(query, "setObject:forKey:", darwinAPI.keychain.cfTrue, darwinAPI.keychain.returnData)
		send(query, "setObject:forKey:", darwinAPI.keychain.matchLimitOne, darwinAPI.keychain.matchLimit)

		var result objc.ID
		status := darwinAPI.keychain.copy(query, &result)
		if status == keychainItemNotFound {
			failed = true
			return
		}
		if status != keychainSuccess || result == 0 {
			failed = true
			return
		}
		defer darwinAPI.cfRelease(result)
		data = objectBytes(result)
	})
	if failed {
		return nil, ErrCredential
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return data, nil
}

func (*nativeMacOS) WriteCredential(
	ctx context.Context,
	service string,
	account string,
	data []byte,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	failed := true
	withPool(func() {
		query := keychainQuery(service, account)
		update := send(class("NSMutableDictionary"), "dictionary")
		send(update, "setObject:forKey:", nsData(data), darwinAPI.keychain.valueData)

		status := darwinAPI.keychain.update(query, update)
		if status == keychainSuccess {
			failed = false
			return
		}
		if status != keychainItemNotFound {
			return
		}

		insert := keychainQuery(service, account)
		send(insert, "setObject:forKey:", nsData(data), darwinAPI.keychain.valueData)
		send(insert, "setObject:forKey:", nsString(service), darwinAPI.keychain.label)
		status = darwinAPI.keychain.add(insert, nil)
		if status == keychainDuplicate {
			updated := send(class("NSMutableDictionary"), "dictionary")
			send(updated, "setObject:forKey:", nsData(data), darwinAPI.keychain.valueData)
			status = darwinAPI.keychain.update(keychainQuery(service, account), updated)
		}
		failed = status != keychainSuccess
	})
	if failed {
		return ErrCredential
	}
	return ctx.Err()
}

func (*nativeMacOS) DeleteCredential(
	ctx context.Context,
	service string,
	account string,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	failed := true
	withPool(func() {
		status := darwinAPI.keychain.delete(keychainQuery(service, account))
		failed = status != keychainSuccess && status != keychainItemNotFound
	})
	if failed {
		return ErrCredential
	}
	return ctx.Err()
}

func keychainQuery(service, account string) objc.ID {
	query := send(class("NSMutableDictionary"), "dictionary")
	send(query, "setObject:forKey:", darwinAPI.keychain.genericPassword, darwinAPI.keychain.class)
	send(query, "setObject:forKey:", nsString(service), darwinAPI.keychain.service)
	send(query, "setObject:forKey:", nsString(account), darwinAPI.keychain.account)
	return query
}

func nsData(data []byte) objc.ID {
	var pointer unsafe.Pointer
	if len(data) > 0 {
		pointer = unsafe.Pointer(&data[0])
	}
	value := send(class("NSData"), "dataWithBytes:length:", pointer, uint64(len(data)))
	runtime.KeepAlive(data)
	return value
}

func objectBytes(data objc.ID) []byte {
	length := objc.Send[int64](data, sel("length"))
	if length <= 0 {
		return []byte{}
	}
	pointer := objc.Send[unsafe.Pointer](data, sel("bytes"))
	if pointer == nil {
		return []byte{}
	}
	return append([]byte(nil), unsafe.Slice((*byte)(pointer), int(length))...)
}
