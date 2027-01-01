import { Controller } from "@hotwired/stimulus"

// Preselects the device's time zone.
export default class extends Controller {
  connect() {
    const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
    if (!zone || this.element.value) return
    if (![...this.element.options].some((option) => option.value === zone)) {
      this.element.add(new Option(zone.replaceAll("_", " "), zone))
    }
    this.element.value = zone
  }
}
