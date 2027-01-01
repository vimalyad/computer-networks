package network.http.Server.Details;


import java.text.SimpleDateFormat;
import java.util.Date;
import java.util.Locale;
import java.util.TimeZone;

public class Response {
    private String HttpVersion;
    private int statusCode;
    private String statusMessage;
    private String contentType;
    private Date date;
    private long contentLength;
    private String content;

    public Response(String httpVersion, int statusCode, String statusMessage, String contentType, long contentLength, String content) {
        this.HttpVersion = httpVersion;
        this.statusMessage = statusMessage;
        this.contentType = contentType;
        this.date = new Date();
        this.contentLength = contentLength;
        this.content = content;
        this.statusCode = statusCode;
    }

    public String getResponseString() {
        StringBuilder responseBuilder = new StringBuilder();
        responseBuilder.append(getHttpVersion()).append(" ").append(statusCode).append(" ").append(statusMessage).append("\r\n");
        responseBuilder.append("Content-Type: ").append(contentType).append("\r\n");
        responseBuilder.append("Content-Length: ").append(contentLength).append("\r\n");

        // Format date in GMT as per HTTP specification
        SimpleDateFormat dateFormat = new SimpleDateFormat("EEE, dd MMM yyyy HH:mm:ss z", Locale.ENGLISH);
        dateFormat.setTimeZone(TimeZone.getTimeZone("GMT"));
        responseBuilder.append("Date: ").append(dateFormat.format(date)).append("\r\n");

        responseBuilder.append("Server: Simple HTTP Server\r\n");
        responseBuilder.append("Connection: close\r\n");
        responseBuilder.append("\r\n");
        if (content != null) {
            responseBuilder.append(content);
        }
        return responseBuilder.toString();
    }

    public String getHttpVersion() { return HttpVersion; }
    public void setHttpVersion(String value) { this.HttpVersion = value; }
    public int getStatusCode() { return statusCode; }
    public void setStatusCode(int value) { this.statusCode = value; }
    public String getStatusMessage() { return statusMessage; }
    public void setStatusMessage(String value) { this.statusMessage = value; }
    public String getContentType() { return contentType; }
    public void setContentType(String value) { this.contentType = value; }
    public Date getDate() { return date; }
    public void setDate(Date value) { this.date = value; }
    public long getContentLength() { return contentLength; }
    public void setContentLength(long value) { this.contentLength = value; }
    public String getContent() { return content; }
    public void setContent(String value) { this.content = value; }
}
