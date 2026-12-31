package e2e

import "testing"

func TestHours(t *testing.T) { want(t, "/info/hours", "9-17") }

func TestBuilding(t *testing.T) { want(t, "/info/building", "floors=3 tills=4") }

func TestOutside(t *testing.T) { want(t, "/info/outside", "parking=40 lockers=12") }

func TestAddress(t *testing.T) { want(t, "/info/address", "Corner, Springfield") }

func TestContact(t *testing.T) { want(t, "/info/contact", "555-0100 help@example.com") }

func TestStaff(t *testing.T) { want(t, "/info/staff", "kim: open late") }

func TestFeatured(t *testing.T) {
	want(t, "/featured", `{"id": "apple", "name": "Apple", "price_cents": 120, "stock": 7}`)
}

func TestMessageOfTheDay(t *testing.T) { want(t, "/motd", "Fresh bread today") }

func TestStockroom(t *testing.T) { want(t, "/info/stockroom", "shelves=60 carts=25") }

func TestEntrance(t *testing.T) { want(t, "/info/entrance", "aisles=8 doors=2") }

func TestPlace(t *testing.T) { want(t, "/info/place", "Elm Road, Freedonia") }

func TestStyle(t *testing.T) { want(t, "/info/style", "oak by sam") }
