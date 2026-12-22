package plus3fdc

import "testing"

// A real uPD765 reports a data field CRC error as ST1.DE together with ST2.DD,
// so a saved image records both.
func TestSavedDataCRCErrorSetsDEAndDD(t *testing.T) {
	d := dsDisk(t)
	tr := d.Track(0, 0)
	_, _, _, _, idEnd, _ := tr.idAt(0)
	start, _, ok := tr.dataAt(idEnd)
	if !ok {
		t.Fatal("no data field")
	}
	tr.data[start] ^= 0xFF // the stored CRC no longer matches

	img, err := d.SerializeDSK()
	if err != nil {
		t.Fatal(err)
	}
	entry := img[dskHeaderSize+sectorInfoOffset:]
	if st1, st2 := entry[4], entry[5]; st1&0x20 == 0 || st2&0x20 == 0 {
		t.Errorf("ST1=%02X ST2=%02X, want bit 5 set in both", st1, st2)
	}
}
