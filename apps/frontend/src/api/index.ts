import { useMemo } from "react";
import { API_URL } from "@/config/env";
import { apiContract } from "@boilerplate/openapi/contracts";
import { useAuth } from "@clerk/clerk-react";
import { initClient } from "@ts-rest/core";
import axios, { type Method, isAxiosError } from "axios";

type Headers = Awaited<
  ReturnType<NonNullable<Parameters<typeof initClient>[1]["api"]>>
>["headers"];

export type TApiClient = ReturnType<typeof useApiClient>;

export const useApiClient = ({ isBlob = false }: { isBlob?: boolean } = {}) => {
  const { getToken } = useAuth();

  return useMemo(
    () =>
      initClient(apiContract, {
        baseUrl: "",
        baseHeaders: {
          "Content-Type": "application/json",
        },
        api: async ({ path, method, headers, body }) => {
          const makeRequest = async (
            retryCount = 0,
          ): Promise<{
            status: number;
            body: unknown;
            headers: Headers;
          }> => {
            const token = await getToken({
              template: "custom",
              skipCache: retryCount > 0,
            });
            try {
              const result = await axios.request<unknown>({
                method: method as Method,
                url: `${API_URL}/api${path}`,
                headers: {
                  ...headers,
                  ...(token ? { Authorization: `Bearer ${token}` } : {}),
                },
                data: body,
                ...(isBlob ? { responseType: "blob" } : {}),
              });
              return {
                status: result.status,
                body: result.data,
                headers: result.headers as unknown as Headers,
              };
            } catch (e: unknown) {
              if (isAxiosError(e)) {
                if (e.response?.status === 401 && retryCount < 2) {
                  return makeRequest(retryCount + 1);
                }

                return {
                  status: e.response?.status ?? 500,
                  body: e.response?.data ?? {
                    message: "Internal server error",
                  },
                  headers:
                    (e.response?.headers as unknown as Headers) ??
                    ({} as Headers),
                };
              }
              throw e;
            }
          };

          return makeRequest();
        },
      }),
    [getToken, isBlob],
  );
};
