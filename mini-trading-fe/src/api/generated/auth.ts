// Generated from specs/003-guest-auth/contracts/auth.openapi.yaml by `npm run gen:api`. Do not edit.

export interface paths {
    "/v1/auth/guest": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Find or create the app's single user and issue a token pair */
        post: operations["signInGuest"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/refresh": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Rotate a refresh token and issue a new pair in the same family */
        post: operations["refreshTokens"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/logout": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** Revoke the refresh token's family. Always 204, whether or not the token existed */
        post: operations["logout"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        RefreshTokenRequest: {
            refreshToken: string;
        };
        /**
         * @example {
         *       "tokenType": "Bearer",
         *       "accessToken": "eyJhbGciOiJIUzI1NiIsImtpZCI6Ii4uLiIsInR5cCI6IkpXVCJ9.e30.signature",
         *       "accessTokenExpiresAt": 1797609600000,
         *       "refreshToken": "3q2-7wAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
         *       "refreshTokenExpiresAt": 1800200700000
         *     }
         */
        TokenPair: {
            /** @enum {string} */
            tokenType: "Bearer";
            /** @description HS256 JWT, valid for 15 minutes. Send as Authorization Bearer. */
            accessToken: string;
            /**
             * Format: int64
             * @description ms since epoch
             */
            accessTokenExpiresAt: number;
            /** @description Opaque, 43 characters of base64url. Single use; store the new one after every refresh. */
            refreshToken: string;
            /**
             * Format: int64
             * @description ms since epoch; 30 days after issue
             */
            refreshTokenExpiresAt: number;
        };
        Error: {
            error: {
                /** @enum {string} */
                code: "invalid_request" | "unauthorized" | "invalid_refresh_token" | "refresh_token_reused" | "rate_limited" | "internal";
                message: string;
                requestId?: string;
            };
        };
    };
    responses: {
        /** @description A new token pair */
        TokenPair: {
            headers: {
                "X-Request-ID": components["headers"]["RequestID"];
                "Cache-Control": components["headers"]["NoStore"];
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["TokenPair"];
            };
        };
        /** @description Malformed JSON, an unknown field, trailing data, a body over 4 KB, or a missing refreshToken */
        InvalidRequest: {
            headers: {
                "X-Request-ID": components["headers"]["RequestID"];
                "Cache-Control": components["headers"]["NoStore"];
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Error"];
            };
        };
        /** @description Too many requests from this client */
        RateLimited: {
            headers: {
                "X-Request-ID": components["headers"]["RequestID"];
                "Cache-Control": components["headers"]["NoStore"];
                "Retry-After": components["headers"]["RetryAfter"];
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Error"];
            };
        };
        /** @description Unexpected failure; no details are given */
        Internal: {
            headers: {
                "X-Request-ID": components["headers"]["RequestID"];
                "Cache-Control": components["headers"]["NoStore"];
                [name: string]: unknown;
            };
            content: {
                "application/json": components["schemas"]["Error"];
            };
        };
    };
    parameters: never;
    requestBodies: never;
    headers: {
        RequestID: string;
        NoStore: "no-store";
        /** @description Seconds to wait */
        RetryAfter: number;
    };
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    signInGuest: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Empty, or an empty object. */
        requestBody?: {
            content: {
                "application/json": Record<string, never>;
            };
        };
        responses: {
            200: components["responses"]["TokenPair"];
            400: components["responses"]["InvalidRequest"];
            429: components["responses"]["RateLimited"];
            500: components["responses"]["Internal"];
        };
    };
    refreshTokens: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RefreshTokenRequest"];
            };
        };
        responses: {
            200: components["responses"]["TokenPair"];
            400: components["responses"]["InvalidRequest"];
            /** @description invalid_refresh_token (unknown or expired) or refresh_token_reused (already used or revoked; the whole family is now revoked). Either way, sign in again with /v1/auth/guest. */
            401: {
                headers: {
                    "X-Request-ID": components["headers"]["RequestID"];
                    "Cache-Control": components["headers"]["NoStore"];
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Error"];
                };
            };
            429: components["responses"]["RateLimited"];
            500: components["responses"]["Internal"];
        };
    };
    logout: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RefreshTokenRequest"];
            };
        };
        responses: {
            /** @description Logged out */
            204: {
                headers: {
                    "X-Request-ID": components["headers"]["RequestID"];
                    "Cache-Control": components["headers"]["NoStore"];
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["InvalidRequest"];
            429: components["responses"]["RateLimited"];
            500: components["responses"]["Internal"];
        };
    };
}
