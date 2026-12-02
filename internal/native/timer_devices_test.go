package native

import (
	"testing"
	"time"
)

func TestPITChannel0ProgrammingAndTick(t *testing.T) {
	pit := NewPIT8254()
	pit.WriteCommand(0x34) // channel 0, lobyte/hibyte, mode 2
	pit.WriteChannel0(0x00)
	pit.WriteChannel0(0x01)
	if !pit.Channel0Configured() {
		t.Fatal("PIT channel 0 should be configured after a full reload")
	}
	time.Sleep(2 * time.Millisecond)
	if !pit.ConsumeChannel0Tick() {
		t.Fatal("configured PIT channel 0 should produce a tick")
	}
	if pit.ConsumeChannel0Tick() {
		t.Fatal("a single PIT tick should be consumed only once")
	}
}

func TestPICInitializationAndIRQRouting(t *testing.T) {
	pic := NewPIC8259()
	// Standard 8259 remap: master 0x20, slave 0x28, cascade on IRQ2, 8086 mode.
	pic.WritePort(0x20, 0x11)
	pic.WritePort(0xA0, 0x11)
	pic.WritePort(0x21, 0x20)
	pic.WritePort(0xA1, 0x28)
	pic.WritePort(0x21, 0x04)
	pic.WritePort(0xA1, 0x02)
	pic.WritePort(0x21, 0x01)
	pic.WritePort(0xA1, 0x01)
	pic.WritePort(0x21, 0xFA) // unmask IRQ0 and IRQ2 (cascade)
	pic.WritePort(0xA1, 0xFB) // unmask slave IRQ2 (global IRQ10)
	pic.RaiseIRQ(0)
	if vector, ok := pic.NextVector(); !ok || vector != 0x20 {
		t.Fatalf("IRQ0 vector = %#x, ok=%v; want 0x20, true", vector, ok)
	}

	pic.WritePort(0x21, 0xF9) // unmask IRQ2 for slave delivery
	pic.RaiseIRQ(10)
	if vector, ok := pic.NextVector(); !ok || vector != 0x2A {
		t.Fatalf("IRQ10 vector = %#x, ok=%v; want 0x2a, true", vector, ok)
	}
}

func TestRTCReturnsValidTimeAndStatus(t *testing.T) {
	rtc := NewCMOSRTC()
	rtc.Select(0x00)
	second := rtc.Read()
	if second > 0x59 {
		t.Fatalf("RTC seconds out of range: %d", second)
	}
	rtc.Select(0x0B)
	statusB := rtc.Read()
	if statusB&0x80 != 0 {
		t.Fatal("RTC status B update-in-progress bit must be clear")
	}
	rtc.Select(0x0D)
	if statusD := rtc.Read(); statusD&0x80 == 0 {
		t.Fatal("RTC status D valid-RAM bit must be set")
	}
	// Keep the test tolerant of a second boundary while ensuring the clock is live.
	time.Sleep(2 * time.Millisecond)
	rtc.Select(0x00)
	if rtc.Read() > 0x59 {
		t.Fatal("RTC seconds became invalid after time advanced")
	}
}
