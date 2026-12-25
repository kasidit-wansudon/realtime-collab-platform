package limit

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLimiter(t *testing.T) {
	now := time.Now()
	l := New(3, time.Minute)
	l.now = func() time.Time { return now }

	for range 3 {
		assert.Zero(t, l.Take("a"))
	}
	for range 100 {
		assert.Equal(t, time.Minute, l.Take("a"), "refused attempts must not make the wait longer")
	}
	assert.Zero(t, l.Take("b"), "keys are independent")

	now = now.Add(45 * time.Second)
	assert.Equal(t, 15*time.Second, l.Take("a"))
	now = now.Add(15 * time.Second)
	assert.Zero(t, l.Take("a"))
	assert.Equal(t, time.Minute, l.Take("a"), "one attempt per interval, not all of them")

	l.Return("a")
	assert.Zero(t, l.Take("a"))

	now = now.Add(time.Hour)
	assert.Zero(t, l.Take("c"))
	assert.Len(t, l.used, 1, "keys with all attempts back are forgotten")
	assert.Zero(t, l.Take("a"))
	assert.Zero(t, l.Take("a"))
	assert.Zero(t, l.Take("a"))
	assert.NotZero(t, l.Take("a"), "a long break does not give more than the burst")
}

func TestTakeAllUsesAllOrNothing(t *testing.T) {
	wide, narrow := New(2, time.Minute), New(1, time.Minute)
	uses := []Use{{wide, "x"}, {narrow, "x"}}
	assert.Zero(t, TakeAll(uses...))
	assert.NotZero(t, TakeAll(uses...))
	assert.NotZero(t, TakeAll(uses...))
	assert.Zero(t, wide.Take("x"), "a refused attempt costs nothing")
}

func TestClient(t *testing.T) {
	proxies, err := ParseProxies("10.0.0.0/8, 192.0.2.7,fd00::/8")
	require.NoError(t, err)

	for _, c := range []struct {
		name, peer string
		forwarded  []string
		want       string
	}{
		{"direct", "203.0.113.5:1000", nil, "203.0.113.5"},
		{"a header from the client itself is ignored", "203.0.113.5:1000", []string{"1.1.1.1"}, "203.0.113.5"},
		{"behind a proxy", "10.0.0.2:1000", []string{"203.0.113.5"}, "203.0.113.5"},
		{"behind two proxies", "10.0.0.2:1000", []string{"203.0.113.5, 192.0.2.7"}, "203.0.113.5"},
		{"what the client put in front does not count", "10.0.0.2:1000", []string{"1.1.1.1, 203.0.113.5"}, "203.0.113.5"},
		{"not even in a line of its own", "10.0.0.2:1000", []string{"1.1.1.1", "203.0.113.5"}, "203.0.113.5"},
		{"nor when it claims to be a proxy", "10.0.0.2:1000", []string{"10.9.9.9, 203.0.113.5"}, "203.0.113.5"},
		{"a proxy without the header", "10.0.0.2:1000", nil, "10.0.0.2"},
		{"rubbish", "10.0.0.2:1000", []string{"unknown"}, "10.0.0.2"},
		{"a client in the network of the proxies", "10.0.0.2:1000", []string{"10.0.0.9"}, "10.0.0.9"},
		{"IPv4 written as IPv6", "[::ffff:10.0.0.2]:1000", []string{"::ffff:203.0.113.5"}, "203.0.113.5"},
		{"IPv6 counts by network", "[2001:db8:1:2:3:4:5:6]:1000", nil, "2001:db8:1:2::/64"},
	} {
		r := &http.Request{RemoteAddr: c.peer, Header: http.Header{"X-Forwarded-For": c.forwarded}}
		assert.Equal(t, c.want, proxies.Client(r), c.name)
	}

	nobody, err := ParseProxies("")
	require.NoError(t, err)
	r := &http.Request{RemoteAddr: "10.0.0.2:1000", Header: http.Header{"X-Forwarded-For": {"1.1.1.1"}}}
	assert.Equal(t, "10.0.0.2", nobody.Client(r), "without a setting nobody is believed")

	_, err = ParseProxies("10.0.0.0/8,nginx")
	assert.ErrorContains(t, err, "nginx")
}
