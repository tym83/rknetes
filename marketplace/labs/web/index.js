// Marks the labs that this browser has solved.
import { isPassed } from "./passed.js";

for (const link of document.querySelectorAll("a[data-lab]")) {
  if (isPassed(link.dataset.lab)) link.closest("li").append(" (done)");
}
