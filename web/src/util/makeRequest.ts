const API_BASE_URL = import.meta.env.VITE_BASE_URL || "";

export const makeRequest = async <T>(
  endpoint: string,
  version: string = "v1",
  options: RequestInit = {},
  baseUrl: string = API_BASE_URL
): Promise<T> => {
  const res = await fetch(`${baseUrl}/api/${version}/${endpoint}`, {
    ...options,
    headers: {
      "Content-Type": "application/json",
      ...(options.headers || {}),
    },
  });

  if (!res.ok) {
    const message = await res.text();
    if (message) {
      throw new Error(message);
    } else {
      throw new Error(`API request ${res.status}`);
    }
  }

  const response: T = (await res.json()) as T;

  return response;
};

export const makePostRequest = async <T>(
  endpoint: string,
  body: unknown,
  version: string = "v1",
  options: RequestInit = {}
): Promise<T> => {
  return makeRequest<T>(endpoint, version, {
    method: "POST",
    body: JSON.stringify(body),
    ...options,
  });
};

export const makeGetRequest = async <T>(
  endpoint: string,
  version: string = "v1",
  options: RequestInit = {}
): Promise<T> => {
  return makeRequest<T>(endpoint, version, {
    method: "GET",
    ...options,
  });
};
