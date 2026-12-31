package e2e

import "testing"

func TestStandardFee(t *testing.T) { want(t, "/fee/standard", "fee=500") }

func TestExpressFee(t *testing.T) { want(t, "/fee/express", "fee=900") }

func TestCacheNames(t *testing.T) { want(t, "/cache/names?name=x", "x.chart x.prov") }

func TestCouriers(t *testing.T) { want(t, "/couriers", "ada,bo,cy") }

func TestCourierTable(t *testing.T) {
	if got := ctl(t, "table", "/couriers"); got != "1. ada\n2. bo\n3. cy" {
		t.Fatalf("table %q", got)
	}
}

func TestDiscount(t *testing.T) {
	want(t, "/discount?cents=2000", "pay=1800")
	want(t, "/discount?cents=100", "pay=100")
}

func TestTaxEU(t *testing.T) { want(t, "/tax?region=eu", "tax=20") }

func TestTaxUK(t *testing.T) { want(t, "/tax?region=uk", "tax=17") }

func TestLargestOrder(t *testing.T) { want(t, "/largest", "largest=1200") }

func TestWeightLimit(t *testing.T) {
	want(t, "/weight?kg=30", "ok=true")
	want(t, "/weight?kg=31", "ok=false")
}

func TestZone(t *testing.T) { want(t, "/zone?region=us", "far") }

func TestRegion(t *testing.T) { want(t, "/region", "region=eu") }

func TestGreeting(t *testing.T) { want(t, "/greeting", "hello") }

func TestNoPromotion(t *testing.T) { want(t, "/promo", "no promotion") }

func TestShipPost(t *testing.T) { want(t, "/ship?by=post", "total=300 insured=false") }

func TestShipCourier(t *testing.T) { want(t, "/ship?by=courier", "total=750 insured=true") }
