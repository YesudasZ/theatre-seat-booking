// Brings an item of a row that scrolls sideways (the date strip, the showtime
// row) into the middle of the row when it is out of view, for example a day
// chosen through the address on a phone. Only the row scrolls, never the page:
// element.scrollIntoView would also scroll the page to reach the item.
// An item that is already in view stays where it is.
export function centreInRow(row: HTMLElement, item: Element): void {
  const rowBox = row.getBoundingClientRect()
  const itemBox = item.getBoundingClientRect()
  if (itemBox.left < rowBox.left || itemBox.right > rowBox.right) {
    row.scrollLeft += itemBox.left - rowBox.left - (rowBox.width - itemBox.width) / 2
  }
}
