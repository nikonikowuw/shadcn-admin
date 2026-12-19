import { useEffect, useState } from 'react'
import { apiFetchResponse } from '@/lib/api-client'

const API_PREFIX = '/api/v1'
const inFlightBlobs = new Map<string, Promise<Blob>>()

function toRelativeApiPath(url: string): string {
  return url.startsWith(API_PREFIX) ? url.slice(API_PREFIX.length) : url
}

function fetchBlobShared(apiPath: string): Promise<Blob> {
  const existing = inFlightBlobs.get(apiPath)
  if (existing) return existing

  const promise = apiFetchResponse(apiPath, { method: 'GET' })
    .then((res) => res.blob())
    .finally(() => {
      inFlightBlobs.delete(apiPath)
    })
  inFlightBlobs.set(apiPath, promise)
  return promise
}

export interface AuthenticatedObjectUrlState {
  url: string | undefined
  isLoading: boolean
  error: unknown
}

/**
 * Fetches an authenticated image endpoint using the in-memory Access JWT
 * (never query tokens), deduplicates concurrent requests for the same URL,
 * and returns a scoped object URL plus loading/error state.
 */
export function useAuthenticatedObjectUrl(
  src?: string | null
): AuthenticatedObjectUrlState {
  const [resolved, setResolved] = useState<{
    src: string
    blobUrl?: string
    error?: unknown
  } | null>(null)

  useEffect(() => {
    if (!src) return
    let active = true
    let createdUrl: string | undefined

    void fetchBlobShared(toRelativeApiPath(src))
      .then((blob) => {
        if (!active) return
        createdUrl = URL.createObjectURL(blob)
        setResolved({ src, blobUrl: createdUrl })
      })
      .catch((error: unknown) => {
        if (!active) return
        setResolved({ src, error })
      })

    return () => {
      active = false
      if (createdUrl) {
        URL.revokeObjectURL(createdUrl)
      }
    }
  }, [src])

  if (!src) {
    return { url: undefined, isLoading: false, error: undefined }
  }
  if (!resolved || resolved.src !== src) {
    return { url: undefined, isLoading: true, error: undefined }
  }
  return {
    url: resolved.blobUrl,
    isLoading: false,
    error: resolved.error,
  }
}
