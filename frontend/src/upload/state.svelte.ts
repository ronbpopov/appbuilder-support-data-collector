import type { ProjectInfo } from "../../bindings/github.com/sillsdev/appbuilder-support-data-collector";
import type { ProjectDataSelection } from "../components/projectData";

/**
 * Details shared between the pages of the upload wizard. Pages read and write
 * this instead of keeping their own state, so choices survive Back and Next,
 * and `isShown()` checks can depend on choices made on earlier pages.
 */
export const upload = $state({
  /** The project to upload, once it has been loaded. */
  project: undefined as ProjectInfo | undefined,
  /** Where the support data will be sent. */
  uploadUrl: "",
  /** The upload URL that Scriptoria issued an upload token for, or "" if none. The token itself is kept in Go. */
  accessGrantedFor: "",
  /** The project data categories requested by support and selected for upload. */
  selectedProjectData: {
    projectConfiguration: true,
    projectContent: true,
    mediaResources: false,
    customFiles: false,
    firebaseConfiguration: false,
    analyticsConfiguration: false,
    iosSigning: false,
    androidSigning: false,
    buildDiagnostics: false,
  } as ProjectDataSelection,
});
