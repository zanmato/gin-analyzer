import { type Ref } from 'vue'
import { useHttp } from '@/composables/useHttp'

// Utility types for API requests and responses
export type ApiResponse<T> = {
  data: T;
  error?: string;
  status: number;
};

export type ApiError = {
  error: string;
  status: number;
};

// Request/Response wrapper types
export type ListResponse<T> = T[];
export type SingleResponse<T> = T;

// Common query parameters
export type PaginationParams = {
  offset?: number;
  limit?: number;
};

export type SearchParams = {
  query?: string;
} & PaginationParams;

// HTTP method enum
export enum HttpMethod {
  GET = 'GET',
  POST = 'POST',
  PUT = 'PUT',
  DELETE = 'DELETE',
  PATCH = 'PATCH',
  HEAD = 'HEAD',
  OPTIONS = 'OPTIONS'
}

// Route parameter helpers
export type PathParams = Record<string, string | number>;
export type QueryParams = Record<string, string | number | boolean | undefined>;

/**
 * Build URL with path parameters
 * Replaces :param placeholders with actual values
 */
export function buildApiUrl(path: string, pathParams?: PathParams): string {
  if (!pathParams) return path

  let url = path
  Object.entries(pathParams).forEach(([key, value]) => {
    url = url.replace(`:${key}`, String(value))
  })

  return url
}

/**
 * Clean undefined values from query parameters
 * Axios will handle the query string building
 */
export function cleanQueryParams(queryParams?: QueryParams): QueryParams | undefined {
  if (!queryParams) return undefined

  const cleaned: QueryParams = {}
  Object.entries(queryParams).forEach(([key, value]) => {
    if (value !== undefined) {
      cleaned[key] = value
    }
  })

  return Object.keys(cleaned).length > 0 ? cleaned : undefined
}

/**
 * Extract route parameters from a path template
 * Example: extractRouteParams('/users/:id/posts/:postId') returns ['id', 'postId']
 */
export function extractRouteParams(path: string): string[] {
  const matches = path.match(/:(\w+)/g)
  return matches ? matches.map(match => match.substring(1)) : []
}

/**
 * Validate that all required path parameters are provided
 */
export function validatePathParams(path: string, pathParams?: PathParams): void {
  const requiredParams = extractRouteParams(path)

  if (requiredParams.length === 0) return

  if (!pathParams) {
    console.warn(`Missing required path parameters: ${requiredParams.join(', ')}`)
    return
  }

  const missingParams = requiredParams.filter(param =>
    pathParams[param] === undefined || pathParams[param] === null
  )

  if (missingParams.length > 0) {
    console.warn(`Missing required path parameters: ${missingParams.join(', ')}`)
  }
}

/**
 * Generic API request function
 */
export const apiRequest = async <T>(
    loading: Ref<boolean>,
    error: Ref<ApiError | null>,
    method: string,
    path: string,
    options: {
      pathParams?: PathParams
      queryParams?: QueryParams
      body?: any
    } = {}
  ): Promise<ApiResponse<T>> => {
    loading.value = true
    error.value = null

    const http = useHttp()

    try {
      // Validate path parameters
      validatePathParams(path, options.pathParams)

      // Build URL
      const url = buildApiUrl(path, options.pathParams)

      // Clean query parameters
      const queryParams = cleanQueryParams(options.queryParams)

      // Prepare axios config
      const config: any = {
        method: method.toLowerCase(),
        url,
        params: queryParams,
      }

      // Add request body for POST/PUT/PATCH
      if (options.body && ['post', 'put', 'patch'].includes(method.toLowerCase())) {
        config.data = options.body
      }

      // Make request using axios via useHttp
      const response = await http.request<T>(config)

      return {
        data: response.data,
        status: response.status,
      }
    } catch (err: any) {
      const apiError: ApiError = {
        error: err.response?.data?.message || err.message || 'Unknown error',
        status: err.response?.status || 500,
        details: err.response?.data,
      }
      error.value = apiError
      throw apiError
    } finally {
      loading.value = false
    }
  }
