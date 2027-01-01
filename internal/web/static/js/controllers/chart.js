import { Controller } from "@hotwired/stimulus"

// Shows the numbers behind the bar or dot under the finger or pointer.
export default class extends Controller {
  static targets = ["readout"]

  show(event) {
    const column = event.target.closest("[data-detail]")
    if (!column || column === this.active) return
    this.active?.classList.remove("active")
    column.classList.add("active")
    this.active = column
    this.readoutTarget.textContent = column.dataset.detail
  }
}
