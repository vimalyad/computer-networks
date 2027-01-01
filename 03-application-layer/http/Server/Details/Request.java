package network.http.Server.Details;


public class Request {
    private Method method;
    private String path;
    private String HttpVersion;


    public Request(String httpVersion, Method method, String path) {
        this.HttpVersion = httpVersion;
        this.path = path;
        this.method = method;
    }

    public String getRequestString() {
        return method + " " + path + " " + getHttpVersion() + "\r\n" +
                "\r\n";
    }

    public Method getMethod() { return method; }
    public void setMethod(Method value) { this.method = value; }
    public String getPath() { return path; }
    public void setPath(String value) { this.path = value; }
    public String getHttpVersion() { return HttpVersion; }
    public void setHttpVersion(String value) { this.HttpVersion = value; }
}
