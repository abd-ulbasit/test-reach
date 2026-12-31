package e2e

import "testing"

func TestListProducts(t *testing.T) { want(t, "/products", "Apple,Pear,Pepper") }

func TestProductCount(t *testing.T) { want(t, "/products/count", "kinds=3 units=22") }

func TestProductJSON(t *testing.T) {
	want(t, "/products/item?id=apple", `{"id":"apple","name":"Apple","price_cents":120,"stock":7}`)
}

func TestSearch(t *testing.T) {
	want(t, "/products/search?q=pe", "pear pepper")
	want(t, "/products/search?q=ap", "apple")
}

func TestStock(t *testing.T) {
	want(t, "/stock?id=apple", "free=5")
	want(t, "/stock?id=pear", "free=3")
}
