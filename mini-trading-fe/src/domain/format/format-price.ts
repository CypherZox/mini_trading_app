/** Display form of a live price. Two decimal places, as on the Trade page. */
export function formatPrice(price: number): string {
  return `$${price.toFixed(2)}`;
}
