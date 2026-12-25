package api

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kasidit-wansudon/realtime-collab-platform/backend/internal/limit"
)

// attempts limits how often somebody may try to sign in, to sign up, to use a recovery
// code, or to give the current password again. A limit is a number of attempts at once
// and then one per interval, so nobody ever waits longer than one interval for the next
// attempt.
//
// Only wrong passwords count for signing in. The account limit stops guessing from
// many addresses. Alone it would let strangers keep the owner out, so a browser that
// has signed in to the account before has attempts of its own that nobody else can use
// up. Sessions that exist are never affected.
//
// Recovery codes are counted apart, because whoever needs one has often used up the
// attempts to sign in. They have no account limit: a code of 100 random bits cannot be
// guessed from many addresses either, so the limit could only keep the owner out.
type attempts struct {
	signInAddress *limit.Limiter // one address, all accounts
	signInPair    *limit.Limiter // one address, one account
	signInAccount *limit.Limiter // one account, all addresses that are not known
	signInDevice  *limit.Limiter // one account in a browser it was used in before

	signUpAddress *limit.Limiter
	signUpAccount *limit.Limiter

	recoverAddress *limit.Limiter
	recoverPair    *limit.Limiter
	recoverDevice  *limit.Limiter

	password *limit.Limiter // the current password, asked again to change it or for a new code
}

func newAttempts() *attempts {
	return &attempts{
		signInAddress: limit.New(20, 30*time.Second),
		signInPair:    limit.New(5, time.Minute),
		signInAccount: limit.New(100, 15*time.Second),
		signInDevice:  limit.New(5, time.Minute),
		signUpAddress: limit.New(20, 3*time.Minute),
		signUpAccount: limit.New(5, 15*time.Second),

		recoverAddress: limit.New(20, 30*time.Second),
		recoverPair:    limit.New(5, time.Minute),
		recoverDevice:  limit.New(5, time.Minute),

		password: limit.New(5, time.Minute),
	}
}

// account is the key of an email address. The database ignores case as well.
func account(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// signIn returns what an attempt to sign in uses. device is empty for unknown browsers.
func (a *attempts) signIn(address, email, device string) []limit.Use {
	if device != "" {
		return []limit.Use{{Limiter: a.signInDevice, Key: device}}
	}
	return []limit.Use{
		{Limiter: a.signInAddress, Key: address},
		{Limiter: a.signInPair, Key: address + " " + account(email)},
		{Limiter: a.signInAccount, Key: account(email)},
	}
}

func (a *attempts) signUp(address, email string) []limit.Use {
	return []limit.Use{
		{Limiter: a.signUpAddress, Key: address},
		{Limiter: a.signUpAccount, Key: account(email)},
	}
}

// recovery returns what an attempt with a recovery code uses, device as in signIn.
func (a *attempts) recovery(address, email, device string) []limit.Use {
	if device != "" {
		return []limit.Use{{Limiter: a.recoverDevice, Key: device}}
	}
	return []limit.Use{
		{Limiter: a.recoverAddress, Key: address},
		{Limiter: a.recoverPair, Key: address + " " + account(email)},
	}
}

func (a *attempts) currentPassword(sessionID string) []limit.Use {
	return []limit.Use{{Limiter: a.password, Key: sessionID}}
}

// allowed uses up one attempt, or answers with 429 when none is left. The attempt is
// taken before the password is checked, so that many requests at once do not get more.
func allowed(c *gin.Context, uses []limit.Use) bool {
	wait := limit.TakeAll(uses...)
	if wait == 0 {
		return true
	}
	seconds := int(math.Ceil(wait.Seconds()))
	c.Header("Retry-After", strconv.Itoa(seconds))
	c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
		"error": fmt.Sprintf("Too many attempts. Please try again in %d seconds.", seconds),
	})
	return false
}
