// A workflow rerun can see artifacts from an earlier attempt in the listing.
// Pass the upload's ID directly to the same Pages API used by actions/deploy-pages.
module.exports = async function deploy({ github, context, core, artifactId }) {
  if (!Number.isSafeInteger(artifactId) || artifactId <= 0) {
    throw new Error('Pages upload did not return a valid artifact ID')
  }
  const route = '/repos/{owner}/{repo}/pages/deployments'
  core.info(`Deploying uploaded Pages artifact ${artifactId}`)
  const { data } = await github.request(`POST ${route}`, {
    ...context.repo,
    artifact_id: artifactId,
    pages_build_version: context.sha,
    oidc_token: await core.getIDToken()
  })
  const params = { ...context.repo, id: data.id || context.sha }
  const deadline = Date.now() + 10 * 60 * 1000
  const failed = new Set(['deployment_failed', 'deployment_content_failed', 'deployment_cancelled', 'deployment_lost'])
  while (Date.now() < deadline) {
    await new Promise(resolve => setTimeout(resolve, 5000))
    let response
    try {
      response = await github.request(`GET ${route}/{id}`, params)
    } catch (error) {
      if (error.status !== 404 && error.status !== 429 && !(error.status >= 500)) throw error
      core.warning(`Pages status check returned HTTP ${error.status}. Retrying.`)
      continue
    }
    const status = response.data.status
    if (status === 'succeed') {
      core.setOutput('page_url', data.page_url)
      core.info(`Pages published artifact ${artifactId}`)
      return
    }
    if (failed.has(status)) throw new Error(`Pages deployment ${params.id}: ${status}`)
  }
  await github.request(`POST ${route}/{id}/cancel`, params)
  throw new Error(`Pages deployment ${params.id} timed out`)
}
