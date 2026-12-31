// Xcode 27 refuses to build targets whose iOS deployment target is below 15.0.
// A few pods (e.g. the RNCAsyncStorage and Auth0 resource bundles) still declare
// 13.x/14.x, which fails the build outright. Raise any pod target below the
// floor in the generated Podfile post_install hook.
const { withPodfile } = require("expo/config-plugins");

const MARKER = "# withMinPodDeploymentTarget";
const FLOOR = "15.1";

const SNIPPET = `
    ${MARKER}
    installer.pods_project.targets.each do |target|
      target.build_configurations.each do |build_config|
        if build_config.build_settings["IPHONEOS_DEPLOYMENT_TARGET"].to_f < ${FLOOR}
          build_config.build_settings["IPHONEOS_DEPLOYMENT_TARGET"] = "${FLOOR}"
        end
      end
    end
`;

module.exports = function withMinPodDeploymentTarget(config) {
  return withPodfile(config, (cfg) => {
    const contents = cfg.modResults.contents;
    if (contents.includes(MARKER)) return cfg;
    const anchor = /post_install do \|installer\|\n/;
    if (!anchor.test(contents)) {
      throw new Error("withMinPodDeploymentTarget: post_install hook not found in Podfile");
    }
    cfg.modResults.contents = contents.replace(anchor, (m) => m + SNIPPET);
    return cfg;
  });
};
