package optimize

import "math/big"

// interval is a set of Python ints: every n with lo <= n <= hi, where a nil
// bound is unbounded on that side. The zero interval is every int; none is the
// empty set, the value of code that never runs. An interval is never changed
// after it is built.
type interval struct {
	lo, hi *big.Int
	none   bool
}

// bounds are the candidate extremes of an operation on intervals.
type bounds []*big.Int

var (
	bottom = interval{none: true}
	minI32 = big.NewInt(-1 << 31)
	maxI32 = big.NewInt(1<<31 - 1)
	minI64 = big.NewInt(-1 << 63)
	maxI64 = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 63), big.NewInt(1))

	// guard bounds the induction variable of a counted loop whose stop is
	// not known to be small: clampi64 saturates at +-guard, which leaves room
	// for a step of up to maxStep before i64 overflows. A clamped loop starts
	// within +-startGuard, so reaching the guard takes at least
	// (guard-startGuard)/maxStep = 2^59 iterations.
	guard      = new(big.Int).Lsh(big.NewInt(1), 62)
	negGuard   = new(big.Int).Neg(guard)
	startGuard = new(big.Int).Lsh(big.NewInt(1), 61)
	maxStep    = big.NewInt(4)

	// maxShift is the largest shift count the interval arithmetic follows.
	maxShift = big.NewInt(4096)
)

// StepOK reports whether n is a loop step that cannot overflow an i64 that is
// within the guard.
func stepOK(n *big.Int) bool {
	return n.Sign() != 0 && n.CmpAbs(maxStep) <= 0
}

// Len is the interval of len(): minivm sequences are indexed by i32.
func lenRange() interval {
	return span(big.NewInt(0), maxI32)
}

// Rune is the interval of ord(): a code point.
func runeRange() interval {
	return span(big.NewInt(0), big.NewInt(0x10FFFF))
}

func (a interval) equal(b interval) bool {
	return a.none == b.none && sameBound(a.lo, b.lo) && sameBound(a.hi, b.hi)
}

// Widen returns a with each bound that next moved set to unbounded.
func (a interval) widen(next interval) interval {
	switch {
	case a.none:
		return next
	case next.none:
		return a
	}
	out := a
	if next.lo == nil || a.lo != nil && next.lo.Cmp(a.lo) < 0 {
		out.lo = nil
	}
	if next.hi == nil || a.hi != nil && next.hi.Cmp(a.hi) > 0 {
		out.hi = nil
	}
	return out
}

// Bits is the width of the narrowest machine integer, 32 or 64, that holds
// every value of a, or 0 when a is unbounded, empty or wider than 64 bits.
func (a interval) width() int {
	switch {
	case !a.finite():
		return 0
	case a.lo.Cmp(minI32) >= 0 && a.hi.Cmp(maxI32) <= 0:
		return 32
	case a.lo.Cmp(minI64) >= 0 && a.hi.Cmp(maxI64) <= 0:
		return 64
	}
	return 0
}

// AtMin reports whether a may hold the smallest integer of the given width.
func (a interval) atMin(bits int) bool {
	min := minI32
	if bits == 64 {
		min = minI64
	}
	return !a.none && (a.lo == nil || a.lo.Cmp(min) <= 0)
}

// Below returns every integer smaller than some value of a; AtMost, Above and
// AtLeast the integers at most, greater than and at least some value of a.
func (a interval) below() interval {
	return interval{hi: minusOne(a.hi)}
}

func (a interval) atMost() interval {
	return interval{hi: a.hi}
}

func (a interval) above() interval {
	return interval{lo: plusOne(a.lo)}
}

func (a interval) atLeast() interval {
	return interval{lo: a.lo}
}

// Has reports whether n is a member of a.
func (a interval) has(n int64) bool {
	v := big.NewInt(n)
	return !a.none && (a.lo == nil || a.lo.Cmp(v) <= 0) && (a.hi == nil || a.hi.Cmp(v) >= 0)
}

// HiBelow reports whether every value of a is smaller than n.
func (a interval) hiBelow(n int64) bool {
	return a.hi != nil && a.hi.Cmp(big.NewInt(n)) < 0
}

// startOK reports whether every value of a lies within the start range of a
// clamped loop.
func (a interval) startOK() bool {
	return a.within(startGuard)
}

// Guarded reports whether every value of a lies within the guard of clampi64.
func (a interval) guarded() bool {
	return a.within(guard)
}

// Within reports whether every value of a lies in [-bound, bound].
func (a interval) within(bound *big.Int) bool {
	return a.finite() && a.lo.CmpAbs(bound) <= 0 && a.hi.CmpAbs(bound) <= 0
}

func (a interval) add(b interval) interval {
	if a.none || b.none {
		return bottom
	}
	return interval{lo: bound(a.lo, b.lo, (*big.Int).Add), hi: bound(a.hi, b.hi, (*big.Int).Add)}
}

func (a interval) invert() interval {
	return a.neg().sub(point(big.NewInt(1)))
}

func (a interval) sub(b interval) interval {
	if a.none || b.none {
		return bottom
	}
	return interval{lo: bound(a.lo, b.hi, (*big.Int).Sub), hi: bound(a.hi, b.lo, (*big.Int).Sub)}
}

func (a interval) neg() interval {
	if a.none {
		return bottom
	}
	return interval{lo: negBound(a.hi), hi: negBound(a.lo)}
}

func (a interval) mul(b interval) interval {
	switch {
	case a.none || b.none:
		return bottom
	case a.finite() && b.finite():
		return a.products(b, (*big.Int).Mul).hull()
	}
	if c, ok := b.isPoint(); ok {
		return a.scale(c)
	}
	if c, ok := a.isPoint(); ok {
		return b.scale(c)
	}
	return interval{}
}

// scale multiplies every value by the constant c.
func (a interval) scale(c *big.Int) interval {
	switch c.Sign() {
	case 0:
		return point(c)
	case 1:
		return interval{lo: mulBound(a.lo, c), hi: mulBound(a.hi, c)}
	}
	return interval{lo: mulBound(a.hi, c), hi: mulBound(a.lo, c)}
}

func point(n *big.Int) interval {
	return interval{lo: n, hi: n}
}

// FloorDiv is the interval of a // b over the divisors that do not raise.
func (a interval) floorDiv(b interval) interval {
	out := bottom
	for _, d := range b.nonzero() {
		out = out.join(a.floorDivBy(d))
	}
	return out
}

func (a interval) floorDivBy(d interval) interval {
	if c, ok := d.isPoint(); ok {
		if c.Sign() > 0 {
			return interval{lo: divBound(a.lo, c), hi: divBound(a.hi, c)}
		}
		return interval{lo: divBound(a.hi, c), hi: divBound(a.lo, c)}
	}
	if !a.finite() {
		return interval{}
	}
	cands := a.products(d, floorQuo)
	if !d.finite() {
		cands = append(cands, big.NewInt(0), big.NewInt(-1))
	}
	return cands.hull()
}

func (a interval) isPoint() (*big.Int, bool) {
	if a.none || a.lo == nil || a.hi == nil || a.lo.Cmp(a.hi) != 0 {
		return nil, false
	}
	return a.lo, true
}

// Mod is the interval of a % b over the divisors that do not raise: the result
// takes the sign of the divisor and is smaller than it.
func (a interval) mod(b interval) interval {
	out := bottom
	for _, d := range b.nonzero() {
		out = out.join(a.modBy(d))
	}
	return out
}

func (a interval) join(b interval) interval {
	switch {
	case a.none:
		return b
	case b.none:
		return a
	}
	return interval{lo: loMin(a.lo, b.lo), hi: hiMax(a.hi, b.hi)}
}

func (a interval) modBy(d interval) interval {
	if d.lo != nil && d.lo.Sign() > 0 {
		hi := minusOne(d.hi)
		if a.nonneg() {
			if a.hi != nil && d.lo.Cmp(a.hi) > 0 {
				return a
			}
			hi = hiMin(hi, a.hi)
		}
		return span(big.NewInt(0), hi)
	}
	lo := plusOne(d.lo)
	if a.hi != nil && a.hi.Sign() <= 0 {
		lo = loMax(lo, a.lo)
	}
	return span(lo, big.NewInt(0))
}

func (a interval) and(b interval) interval {
	switch {
	case a.none || b.none:
		return bottom
	case a.nonneg() && b.nonneg():
		return span(big.NewInt(0), hiMin(a.hi, b.hi))
	case a.nonneg():
		return span(big.NewInt(0), a.hi)
	case b.nonneg():
		return span(big.NewInt(0), b.hi)
	}
	return a.envelope(b)
}

func (a interval) or(b interval) interval {
	if a.none || b.none {
		return bottom
	}
	if a.nonneg() && b.nonneg() && a.hi != nil && b.hi != nil {
		return span(loMax(a.lo, b.lo), a.pow2Minus1(b))
	}
	return a.envelope(b)
}

func (a interval) xor(b interval) interval {
	if a.none || b.none {
		return bottom
	}
	if a.nonneg() && b.nonneg() && a.hi != nil && b.hi != nil {
		return span(big.NewInt(0), a.pow2Minus1(b))
	}
	return a.envelope(b)
}

// NonNeg reports whether every value is at least 0.
func (a interval) nonneg() bool {
	return !a.none && a.lo != nil && a.lo.Sign() >= 0
}

// envelope bounds any bitwise combination of a and b by the two's complement
// width of the widest bound.
func (a interval) envelope(b interval) interval {
	if !a.finite() || !b.finite() {
		return interval{}
	}
	k := max(bits(a.lo), bits(a.hi), bits(b.lo), bits(b.hi))
	m := new(big.Int).Lsh(big.NewInt(1), uint(k))
	return interval{lo: new(big.Int).Neg(m), hi: new(big.Int).Sub(m, big.NewInt(1))}
}

// Shl is the interval of a << b over the counts that do not raise.
func (a interval) shl(b interval) interval {
	b = b.meet(span(big.NewInt(0), nil))
	switch {
	case a.none || b.none:
		return bottom
	case a.lo != nil && a.hi != nil && a.lo.Sign() == 0 && a.hi.Sign() == 0:
		return a
	case !a.finite() || b.hi == nil || b.hi.Cmp(maxShift) > 0:
		return interval{}
	}
	return a.products(b, shiftLeft).hull()
}

func (a interval) finite() bool {
	return !a.none && a.lo != nil && a.hi != nil
}

// Shr is the interval of a >> b over the counts that do not raise.
func (a interval) shr(b interval) interval {
	b = b.meet(span(big.NewInt(0), nil))
	if a.none || b.none {
		return bottom
	}
	return interval{lo: a.shrBound(b, a.lo, (*big.Int).Cmp), hi: a.shrBound(b, a.hi, func(x, y *big.Int) int { return y.Cmp(x) })}
}

// shrBound is the smallest (or, with the reversed cmp, largest) value of
// x >> n over the counts n of b.
func (a interval) shrBound(b interval, x *big.Int, cmp func(x, y *big.Int) int) *big.Int {
	if x == nil {
		return nil
	}
	best := shiftRight(x, b.lo)
	if b.hi != nil {
		if c := shiftRight(x, b.hi); cmp(c, best) < 0 {
			best = c
		}
		return best
	}
	limit := big.NewInt(0)
	if x.Sign() < 0 {
		limit = big.NewInt(-1)
	}
	if cmp(limit, best) < 0 {
		best = limit
	}
	return best
}

// Clamp saturates every value at plus or minus the guard, like clampi64.
func (a interval) clamp() interval {
	if a.none {
		return bottom
	}
	return interval{lo: clampBound(a.lo, -1), hi: clampBound(a.hi, 1)}
}

// nonzero splits b into the parts below and above 0, dropping 0 (a zero
// divisor raises, so no value comes from it).
func (b interval) nonzero() []interval {
	var parts []interval
	for _, p := range []interval{b.meet(span(nil, big.NewInt(-1))), b.meet(span(big.NewInt(1), nil))} {
		if !p.none {
			parts = append(parts, p)
		}
	}
	return parts
}

func (a interval) meet(b interval) interval {
	if a.none || b.none {
		return bottom
	}
	return span(loMax(a.lo, b.lo), hiMin(a.hi, b.hi))
}

func span(lo, hi *big.Int) interval {
	if lo != nil && hi != nil && lo.Cmp(hi) > 0 {
		return bottom
	}
	return interval{lo: lo, hi: hi}
}

// products applies op to every pair of bounds of a and b. Both are finite
// unless op is only asked about finite ends.
func (a interval) products(b interval, op func(z, x, y *big.Int) *big.Int) bounds {
	var out bounds
	for _, x := range []*big.Int{a.lo, a.hi} {
		for _, y := range []*big.Int{b.lo, b.hi} {
			if x != nil && y != nil {
				out = append(out, op(new(big.Int), x, y))
			}
		}
	}
	return out
}

func (a interval) pow2Minus1(b interval) *big.Int {
	k := max(a.hi.BitLen(), b.hi.BitLen())
	return new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), uint(k)), big.NewInt(1))
}

// hull is the smallest interval that holds every candidate.
func (vals bounds) hull() interval {
	lo, hi := vals[0], vals[0]
	for _, v := range vals[1:] {
		if v.Cmp(lo) < 0 {
			lo = v
		}
		if v.Cmp(hi) > 0 {
			hi = v
		}
	}
	return interval{lo: lo, hi: hi}
}

func clampBound(n *big.Int, side int) *big.Int {
	switch {
	case n == nil:
		return new(big.Int).Mul(guard, big.NewInt(int64(side)))
	case n.Cmp(guard) > 0:
		return guard
	case n.Cmp(negGuard) < 0:
		return negGuard
	}
	return n
}

func shiftLeft(z, x, n *big.Int) *big.Int {
	return z.Lsh(x, uint(n.Uint64()))
}

func shiftRight(x, n *big.Int) *big.Int {
	if n.Cmp(maxShift) > 0 {
		n = maxShift
	}
	return new(big.Int).Rsh(x, uint(n.Uint64()))
}

func bound(x, y *big.Int, op func(z, x, y *big.Int) *big.Int) *big.Int {
	if x == nil || y == nil {
		return nil
	}
	return op(new(big.Int), x, y)
}

func negBound(x *big.Int) *big.Int {
	if x == nil {
		return nil
	}
	return new(big.Int).Neg(x)
}

func mulBound(x, c *big.Int) *big.Int {
	if x == nil {
		return nil
	}
	return new(big.Int).Mul(x, c)
}

func divBound(x, c *big.Int) *big.Int {
	if x == nil {
		return nil
	}
	return floorQuo(new(big.Int), x, c)
}

func floorQuo(z, x, y *big.Int) *big.Int {
	r := new(big.Int)
	z.QuoRem(x, y, r)
	if r.Sign() != 0 && r.Sign() != y.Sign() {
		z.Sub(z, big.NewInt(1))
	}
	return z
}

func minusOne(x *big.Int) *big.Int {
	if x == nil {
		return nil
	}
	return new(big.Int).Sub(x, big.NewInt(1))
}

func plusOne(x *big.Int) *big.Int {
	if x == nil {
		return nil
	}
	return new(big.Int).Add(x, big.NewInt(1))
}

// bits is the number of bits of n in two's complement without the sign.
func bits(n *big.Int) int {
	if n.Sign() < 0 {
		return new(big.Int).Not(n).BitLen()
	}
	return n.BitLen()
}

func sameBound(a, b *big.Int) bool {
	return a == nil && b == nil || a != nil && b != nil && a.Cmp(b) == 0
}

// loMin and loMax pick among lower bounds (nil is -inf); hiMin and hiMax among
// upper bounds (nil is +inf).
func loMin(a, b *big.Int) *big.Int {
	if a == nil || b == nil {
		return nil
	}
	return minBig(a, b)
}

func loMax(a, b *big.Int) *big.Int {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}
	return maxBig(a, b)
}

func hiMax(a, b *big.Int) *big.Int {
	if a == nil || b == nil {
		return nil
	}
	return maxBig(a, b)
}

func hiMin(a, b *big.Int) *big.Int {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}
	return minBig(a, b)
}

func minBig(a, b *big.Int) *big.Int {
	if a.Cmp(b) <= 0 {
		return a
	}
	return b
}

func maxBig(a, b *big.Int) *big.Int {
	if a.Cmp(b) >= 0 {
		return a
	}
	return b
}
