import { AppError } from '@/shared/errors/app-error';

/** Returns the AppError that the promise rejects with, and fails for any other outcome. */
export async function captureAppError(promise: Promise<unknown>): Promise<AppError> {
  try {
    await promise;
  } catch (error) {
    if (error instanceof AppError) return error;
    throw error;
  }
  throw new Error('Expected the promise to reject');
}
