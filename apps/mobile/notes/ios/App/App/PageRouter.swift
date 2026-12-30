import Capacitor

/// Finds the file of the page a path names. A path with no extension is index.html.
///
/// The router of Capacitor resolves the path against the current directory. The Go runtime makes that the app bundle,
/// whose name has an extension.
struct PageRouter: Router {
    var basePath = ""

    func route(for path: String) -> String {
        (path as NSString).pathExtension.isEmpty ? basePath + "/index.html" : basePath + path
    }
}
