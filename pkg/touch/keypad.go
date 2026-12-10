package touch

// Keypad turns on-screen key touches into matrix presses. Ordinary keys follow
// the finger. CAPS SHIFT and SYMBOL SHIFT latch on a tap and let go when the
// next ordinary key is released, so a single finger can type shifted keys;
// a second tap on a latched shift cancels it. Holding a shift with one finger
// while tapping with another works too. Not safe for concurrent use: the UI
// calls it from its own goroutine.
type Keypad struct {
	press   func(k Key, down bool)
	latched []Key
	// held are the latched shifts with a finger still on them; used are the
	// held ones a key was typed under, which let go when that finger lifts.
	held, used map[Key]bool
}

// NewKeypad returns a keypad that reports presses and releases to press.
func NewKeypad(press func(k Key, down bool)) *Keypad {
	return &Keypad{press: press, held: map[Key]bool{}, used: map[Key]bool{}}
}

func isShift(k Key) bool { return k.Label == "CAPS" || k.Label == "SYM" }

// Latched reports whether k is a shift currently latched down.
func (p *Keypad) Latched(k Key) bool {
	for _, l := range p.latched {
		if l == k {
			return true
		}
	}
	return false
}

// Down handles a finger landing on k.
func (p *Keypad) Down(k Key) {
	if !isShift(k) {
		p.press(k, true)
		return
	}
	if p.Latched(k) {
		p.unlatch(k)
		return
	}
	p.latched = append(p.latched, k)
	p.held[k] = true
	p.press(k, true)
}

// Up handles a finger leaving k (lifted or slid off).
func (p *Keypad) Up(k Key) {
	if isShift(k) {
		delete(p.held, k)
		if p.used[k] {
			p.unlatch(k)
		}
		return
	}
	p.press(k, false)
	for _, l := range append([]Key(nil), p.latched...) {
		if p.held[l] {
			p.used[l] = true
		} else {
			p.unlatch(l)
		}
	}
}

// unlatch lets go of one latched shift.
func (p *Keypad) unlatch(k Key) {
	for i, l := range p.latched {
		if l == k {
			p.latched = append(p.latched[:i], p.latched[i+1:]...)
			p.press(k, false)
		}
	}
	delete(p.used, k)
}

// ReleaseAll lets go of every latched shift.
func (p *Keypad) ReleaseAll() {
	for _, l := range p.latched {
		p.press(l, false)
	}
	p.latched = nil
	clear(p.held)
	clear(p.used)
}
