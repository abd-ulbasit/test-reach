package traps

import "testreach/bench/internal/change"

// files traps: files, folders, links and modes.
func files() []change.Change {
	const products = "data/products/"
	return []change.Change{
		trap("data-changed", "file", "file of a listed folder changes", "TestProductJSON TestFeatured",
			replace(products+"apple.json", `"price_cents": 120`, `"price_cents": 130`)),
		trap("data-new", "folder", "new file in a listed folder", "TestListProducts TestProductCount",
			write(products+"zz-plum.json", "{\"id\": \"plum\", \"name\": \"Plum\", \"price_cents\": 60, \"stock\": 2}\n")),
		trap("data-deleted", "folder", "file deleted from a listed folder", "TestListProducts TestProductCount TestSearch",
			change.Edit{Op: change.Delete, Path: products + "pepper.json"}),
		trap("data-renamed", "folder", "file renamed in a listed folder", "TestListProducts TestSearch",
			change.Edit{Op: change.Rename, Path: products + "pepper.json", To: products + "aaa.json"}),
		trap("template-changed", "file", "template changes", "TestWelcomePage",
			replace("templates/welcome.tmpl", "Welcome to", "Hello from")),
		trap("template-new", "folder", "new template in a folder that is listed", "TestPageIndex",
			write("templates/zz-bye.tmpl", "Bye {{.Item}}\n")),
		trap("behind-own-link", "file", "file behind a link the test made", "TestImportSpring",
			replace("fixtures/spring/items.txt", "tulip", "lily")),
		trap("new-behind-own-link", "folder", "new file behind a link the test made", "TestImportSummer",
			write("fixtures/summer/zz.txt", "fig\n")),
		trap("behind-source-link", "file", "file behind a link in the source tree", "TestThemeColor",
			replace("config/themes/light/colors.txt", "white", "ivory")),
		trap("retarget-folder", "link", "link to a folder points elsewhere", "TestThemeColor TestThemeName",
			change.Edit{Op: change.Link, Path: "config/active", To: "themes/dark"}),
		trap("retarget-file", "link", "link to a file points elsewhere", "TestFeatured",
			change.Edit{Op: change.Link, Path: "data/featured", To: "products/pear.json"}),
		trap("optional-file", "file", "a file that was looked for now exists", "TestFreeShippingLimit",
			write("config/override.json", "{\"free_from\": 100}\n")),
		trap("mode", "file", "executable bit removed", "TestReport TestReportTitle",
			change.Edit{Op: change.Chmod, Path: "scripts/report.sh", Mode: 0o644}),
		trap("script", "file", "child shell script changes", "TestReport",
			replace("scripts/report.sh", `total=$1`, `sum=$1`)),
		trap("open-at-start", "file", "a file that the server opens at start and reads later", "TestNotice",
			replace("config/notice.txt", "Sunday", "Monday")),
		trap("open-folder", "folder", "a folder that one test opens and a later one reads", "TestNotesFirst TestNotesLater",
			write("data/notes/sunday.txt", "rest\n")),
		trap("built-program", "warning", "a program that a test script builds during the run", "TestBuiltByScript",
			replace("tools/greet/main.go", "good day", "good night")),
	}
}
