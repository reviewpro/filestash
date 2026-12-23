@Library('build-utils@master')
import com.reviewpro.*

// Builds the file portal image (docker/Dockerfile, which also runs the regression tests) and,
// on master only, publishes it to ECR as external/filestash (eu-central-1; ECR replication copies
// external/ to the other regions) and creates the git tag. Other branches and pull requests
// only build and test, they publish nothing.
//   - push to master: release candidate X.Y.0-N
//   - master with the CLOSE parameter: release X.Y.0
// The ECR repository has mutable tags, so the pipeline refuses to publish a tag that already exists.

def dockerPipelineUtils = new dockerUtils()
def gitPipelineUtils = new gitUtils()
def jenkinsPipelineUtils = new jenkinsUtils()
def notifierPipelineUtils = new notifierUtils()
def tagPipelineUtils = new tagUtils()
def properties = new jobProperties()

def serviceName = 'filestash'
def ecrPrefix = 'external'
def ecrRepository = "${ecrPrefix}/${serviceName}"
def emailToNotify = 'reviewpro.infrateam@shijigroup.com'
def repositoryUrl = scm.userRemoteConfigs[0].url

def changed = false
def close = false
def publish = false
def nextTag = ''
def dockerName = ''

// True if the tag exists in the ECR repository, false if ECR answers ImageNotFoundException, and the
// build fails on any other error. dockerUtils.ecrHasTag cannot be used for this: Jenkins runs sh with
// -e, so its "...; echo \$?" never reaches the echo when the tag is missing (aws exits 254) and the
// step fails (first master build, 2026-12-23).
def ecrTagExists(String repository, String tag) {
  def marker = '__AWS_STATUS__='
  def raw = withAWS(region: 'eu-central-1') {
    sh(
      script: "set +e; aws ecr describe-images --region eu-central-1 --repository-name ${repository} --image-ids imageTag=${tag} --query 'imageDetails[0].imageDigest' --output text 2>&1; echo \"${marker}\$?\"",
      returnStdout: true
    )
  }
  def idx = raw.lastIndexOf(marker)
  def status = idx >= 0 ? (raw.substring(idx + marker.length()).trim() as Integer) : 1
  def output = (idx >= 0 ? raw.substring(0, idx) : raw).trim()
  if (status == 0) return true
  if (output.contains('ImageNotFoundException')) return false
  error "Cannot check ${repository}:${tag} in ECR: ${output}"
}

// Linux amd64 build agent with its own Docker daemon (same pod template as the Node.js services).
def podYaml = renderPodTemplate('node22.yaml.template', [testContainers: false, kubedockNodeSelector: ''], agentOverrides().build4CPU16G)

pipeline {
  agent {
    kubernetes {
      defaultContainer 'node22'
      yaml podYaml
      showRawYaml false
    }
  }

  options {
    disableConcurrentBuilds()
    skipStagesAfterUnstable()
    office365ConnectorWebhooks([[
      startNotification: false,
      notifySuccess: false,
      notifyAborted: false,
      notifyNotBuilt: false,
      notifyUnstable: true,
      notifyFailure: true,
      notifyBackToNormal: true,
      notifyRepeatedFailure: false,
      timeout: 30000
    ]])
  }

  stages {
    stage('Properties') {
      steps {
        script {
          close = properties.addJavaParams()
        }
      }
    }

    stage('Config') {
      environment {
        GITHUB_CREDS = credentials('github-token-pass')
      }
      steps {
        script {
          gitPipelineUtils.gitConfig(repositoryUrl)
          changed = params.FORCE ? true : jenkinsPipelineUtils.checkChanges(currentBuild)
          publish = env.BRANCH_NAME == 'master' && (changed || close)
          if (publish) {
            nextTag = tagPipelineUtils.getNextTag(close)
            if (ecrTagExists(ecrRepository, nextTag)) {
              error "The tag ${nextTag} already exists in ECR ${ecrRepository}. Refusing to overwrite it (the repository has mutable tags)."
            }
          }
          dockerName = "${serviceName}:${publish ? nextTag : "ci-${env.BUILD_NUMBER}"}"
          echo "changed: ${changed}, close: ${close}, publish: ${publish}, image: ${dockerName}"
        }
      }
    }

    stage('Build') {
      when {
        anyOf {
          expression { changed }
          expression { close }
        }
      }
      steps {
        script {
          withEnv(['DOCKER_HOST=unix:///var/run/docker.sock']) {
            def buildRef = sh(script: 'git rev-parse HEAD', returnStdout: true).trim()
            def releaseVersion = publish ? nextTag : ''
            dockerPipelineUtils.buildCustomCmd(
              "docker build --rm --pull --platform linux/amd64 -f docker/Dockerfile " +
              "--build-arg BUILD_REF=${buildRef} --build-arg RELEASE_VERSION=${releaseVersion} " +
              "-t ${dockerName} ."
            )
          }
        }
      }
    }

    stage('Publish') {
      when {
        expression { publish }
      }
      steps {
        script {
          withEnv(['DOCKER_HOST=unix:///var/run/docker.sock']) {
            dockerPipelineUtils.push(dockerName, ecrPrefix)
          }
          if (!ecrTagExists(ecrRepository, nextTag)) {
            error "The push of ${ecrRepository}:${nextTag} did not land in ECR."
          }
          gitPipelineUtils.publishTag(nextTag, close, false)
        }
      }
    }
  }

  post {
    success {
      script {
        if (currentBuild.previousBuild != null && currentBuild.previousBuild.result != 'SUCCESS') {
          notifierPipelineUtils.notifySuccess(currentBuild, emailToNotify)
        }
      }
    }
    failure {
      script {
        notifierPipelineUtils.notifyError(currentBuild, emailToNotify)
      }
    }
  }
}
