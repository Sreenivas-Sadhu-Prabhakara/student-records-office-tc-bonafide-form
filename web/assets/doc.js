/* The print page: one button. The document itself is drawn by the server from the register. */
(function () {
  "use strict";
  var b = document.getElementById("print-now");
  if (b) b.addEventListener("click", function () { window.print(); });
})();
