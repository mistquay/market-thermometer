import { useEffect } from 'react'
import type { JobStatus } from '../api'

const completionEvent = 'mt:job-complete'

export function publishJobCompletion(job: JobStatus) {
  window.dispatchEvent(new CustomEvent<JobStatus>(completionEvent, { detail: job }))
}

export function useJobPoll(onComplete: (job: JobStatus) => void) {
  useEffect(() => {
    const listener = (event: Event) => {
      const job = (event as CustomEvent<JobStatus>).detail
      if (job) onComplete(job)
    }
    window.addEventListener(completionEvent, listener)
    return () => window.removeEventListener(completionEvent, listener)
  }, [onComplete])
}
