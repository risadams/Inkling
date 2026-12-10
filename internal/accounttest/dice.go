package accounttest

// What a stream of chance is for. Each purpose draws from a stream of its own, so a draw
// added for one leaves every other as it was.
const (
	forAccount uint64 = iota + 1
	forSkeleton
	forThread
	forLetter
	forShelf
	forMessage
	forMember
	forCalendars
	forEvent
)

// dice is the package's one source of chance. It is SplitMix64, written out here and done in
// whole numbers only, so the same accounts come out on every system and under every Go
// release. Nothing about an account may depend on a source of chance the package doesn't own.
type dice struct{ state uint64 }

// roll starts a stream that belongs to the numbers given and to nothing else.
func roll(parts ...uint64) dice {
	state := uint64(0xd1b54a32d192ed03)
	for _, part := range parts {
		state = scramble(state ^ part)
	}
	return dice{state}
}

const stride = 0x9e3779b97f4a7c15

// scramble turns one number into another that shares nothing visible with it.
func scramble(x uint64) uint64 {
	x += stride
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func (d *dice) next() uint64 {
	x := scramble(d.state)
	d.state += stride
	return x
}

// under returns a number from 0 up to n, n not included.
func (d *dice) under(n int) int { return int(d.next() % uint64(n)) }

// between returns a number from low to high, both included.
func (d *dice) between(low, high int) int { return low + d.under(high-low+1) }

// in1000 is true n times in a thousand.
func (d *dice) in1000(n int) bool { return d.under(1000) < n }

// early returns a number under n, the small ones far more often: the least of three.
func (d *dice) early(n int) int { return min(d.under(n), d.under(n), d.under(n)) }

// pick takes one of several, each as likely as the next.
func pick[T any](d *dice, from []T) T { return from[d.under(len(from))] }
