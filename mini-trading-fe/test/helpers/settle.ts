/** Lets every promise that is already able to settle do so. */
export const settlePromises = () => new Promise<void>((resolve) => setTimeout(resolve, 0));
