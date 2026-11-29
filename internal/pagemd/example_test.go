package pagemd_test

import (
	"fmt"

	"github.com/igorrius/homelander-bot/internal/pagemd"
)

func ExampleRender() {
	fmt.Print(pagemd.Render("## 3. Parking\n1. Cars\n2. Bikes, see [rules](#3.1)\n").HTML)
	// Output:
	// <h2 id="r-3">3. Parking</h2>
	// <ol class="pm-ol">
	// <li id="r-3.1"><span class="pm-num">3.1</span> Cars</li>
	// <li id="r-3.2"><span class="pm-num">3.2</span> Bikes, see <a href="#3.1">rules</a></li>
	// </ol>
}
