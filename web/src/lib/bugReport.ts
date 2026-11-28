import type { BuildInfo } from '../api/types'

/** A new GitHub issue with only the version filled in: nothing about this deployment. */
export function bugReportUrl(b: BuildInfo): string {
  const version = b.commit && b.commit !== b.version ? `${b.version} (${b.commit})` : b.version
  const body = `Version: ${version}\n\n**What happened**\n\n\n**Steps to reproduce**\n1. \n\n**What you expected**\n`
  return `${b.repoUrl}/issues/new?body=${encodeURIComponent(body)}`
}
