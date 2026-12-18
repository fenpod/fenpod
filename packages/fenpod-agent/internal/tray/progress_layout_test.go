package tray

import "testing"

func TestIconForView(t *testing.T) {
	cases := []struct {
		v    View
		want IconKind
	}{
		{View{Level: LevelIdle}, IconIdle},
		{View{Level: LevelBusy}, IconBusy},
		{View{Level: LevelBusy, Progress: ProgressView{Waiting: true}}, IconWaiting},
		{View{Level: LevelWarn}, IconWarn},
		{View{Level: LevelOffline}, IconOffline},
	}
	for _, tc := range cases {
		if got := IconForView(tc.v); got != tc.want {
			t.Fatalf("IconForView(%+v)=%v want %v", tc.v, got, tc.want)
		}
	}
}

func TestDrawFenpodIcon(t *testing.T) {
	for _, size := range []int{16, 32} {
		buf := drawFenpodIcon(size, IconBusy)
		if len(buf) != size*size*4 {
			t.Fatalf("size %d len=%d", size, len(buf))
		}
		i := ((size/2)*size + size/2) * 4
		if buf[i+3] == 0 {
			t.Fatalf("size %d center transparent", size)
		}
	}
	plate := iconPlate(IconBusy)
	buf := drawFenpodIcon(32, IconBusy)
	foundPlate := false
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			j := (y*32 + x) * 4
			if buf[j] == plate.B && buf[j+1] == plate.G && buf[j+2] == plate.R && buf[j+3] == plate.A {
				foundPlate = true
				break
			}
		}
	}
	if !foundPlate {
		t.Fatal("plate color missing")
	}
}

func TestPackFenpodICO(t *testing.T) {
	ico := packFenpodICO(IconIdle, 16, 32)
	if len(ico) < 6+16*2 {
		t.Fatalf("too short: %d", len(ico))
	}
	if ico[2] != 1 || ico[4] != 2 { // type=icon, count=2
		t.Fatalf("header type=%d count=%d", ico[2], ico[4])
	}
	if ico[6] != 16 || ico[6+16] != 32 {
		t.Fatalf("sizes %d %d", ico[6], ico[6+16])
	}
}
