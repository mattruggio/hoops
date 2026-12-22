import { Controller } from "@hotwired/stimulus"

// The shot form's quick-add buttons, and a live percentage when both numbers
// are there.
export default class extends Controller {
  static targets = ["attempts", "makes", "percent"]

  connect() {
    this.check()
  }

  add({ params: { field, by } }) {
    const input = field === "makes" ? this.makesTarget : this.attemptsTarget
    input.value = Math.min(Number(input.value) + by, Number(input.max))
    this.check()
  }

  check() {
    const attempts = this.attemptsTarget.valueAsNumber
    const makes = this.makesTarget.valueAsNumber
    const blank = !this.attemptsTarget.value && !this.makesTarget.value
    this.attemptsTarget.setCustomValidity(blank ? "Enter shots taken, shots made, or both." : "")
    this.makesTarget.setCustomValidity(makes > attempts ? "You can't make more shots than you took." : "")
    const ready = attempts > 0 && makes >= 0 && makes <= attempts
    this.percentTarget.hidden = !ready
    if (ready) this.percentTarget.textContent = `${((100 * makes) / attempts).toFixed(1)}%`
  }
}
