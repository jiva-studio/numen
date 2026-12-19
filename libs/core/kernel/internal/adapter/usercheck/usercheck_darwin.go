//go:build darwin && !ios

package usercheck

import (
	"context"
	"fmt"
	"runtime"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// deviceOwnerAuthentication is LAPolicyDeviceOwnerAuthentication: Touch ID or the password of the account.
const deviceOwnerAuthentication = 2

// passcodeNotSet is LAErrorPasscodeNotSet: the account has no password, so the system has no check to ask.
const passcodeNotSet = -5

// reply is what LocalAuthentication answers an evaluation of the policy with.
type reply struct {
	isPassed    bool
	code        int
	description string
}

type selectors struct {
	alloc, begin, drain, release, fromUTF8, evaluate, invalidate, code, described, utf8String objc.SEL
}

func registerSelectors() selectors {
	return selectors{
		alloc:      objc.RegisterName("alloc"),
		begin:      objc.RegisterName("init"),
		drain:      objc.RegisterName("drain"),
		release:    objc.RegisterName("release"),
		fromUTF8:   objc.RegisterName("stringWithUTF8String:"),
		evaluate:   objc.RegisterName("evaluatePolicy:localizedReason:reply:"),
		invalidate: objc.RegisterName("invalidate"),
		code:       objc.RegisterName("code"),
		described:  objc.RegisterName("localizedDescription"),
		utf8String: objc.RegisterName("UTF8String"),
	}
}

func loadFrameworks() error {
	for _, path := range []string{
		"/System/Library/Frameworks/Foundation.framework/Foundation",
		"/System/Library/Frameworks/LocalAuthentication.framework/LocalAuthentication",
	} {
		if _, err := purego.Dlopen(path, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
			return fmt.Errorf("load %s: %w", path, err)
		}
	}
	return nil
}

func checkUser(ctx context.Context, reason string) error {
	if err := loadFrameworks(); err != nil {
		return err
	}
	sel := registerSelectors()

	// The pool belongs to the thread that made it, and the goroutine stays on that thread until it is drained.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel.alloc).Send(sel.begin)
	defer pool.Send(sel.drain)

	check := objc.ID(objc.GetClass("LAContext")).Send(sel.alloc).Send(sel.begin)
	defer check.Send(sel.release)
	replies := make(chan reply, 1)
	block := objc.NewBlock(func(_ objc.Block, isPassed bool, failure objc.ID) {
		replies <- readFailure(sel, isPassed, failure)
	})
	defer block.Release()
	check.Send(sel.evaluate, deviceOwnerAuthentication, objc.ID(objc.GetClass("NSString")).Send(sel.fromUTF8, reason), block)

	select {
	case answer := <-replies:
		return readReply(answer)
	case <-ctx.Done():
		// An invalidated context ends the evaluation with LAErrorAppCancel and calls the block.
		check.Send(sel.invalidate)
		<-replies
		return newCheckError(ctx.Err().Error())
	}
}

func readFailure(sel selectors, isPassed bool, failure objc.ID) reply {
	if failure == 0 {
		return reply{isPassed: isPassed}
	}
	return reply{
		isPassed:    isPassed,
		code:        objc.Send[int](failure, sel.code),
		description: objc.Send[string](failure.Send(sel.described), sel.utf8String),
	}
}

func readReply(answer reply) error {
	if answer.isPassed || answer.code == passcodeNotSet {
		return nil
	}
	if answer.description == "" {
		return newCheckError(fmt.Sprintf("LocalAuthentication error %d", answer.code))
	}
	return newCheckError(answer.description)
}
